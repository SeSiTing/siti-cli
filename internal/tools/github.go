package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	githubTimeout  = 10 * time.Second
	ghRetryTimeout = 5 * time.Second
)

// Leave room for the response headers printed by gh api --include.
type ghOutput []byte

func (b *ghOutput) Write(p []byte) (int, error) {
	if len(*b)+len(p) > maxReleaseBytes+(64<<10) {
		return 0, io.ErrShortBuffer
	}
	*b = append(*b, p...)
	return len(p), nil
}

func ghPath() (string, string) {
	path, err := exec.LookPath("gh")
	if errors.Is(err, exec.ErrNotFound) {
		return "", "not_installed"
	}
	if err != nil || !filepath.IsAbs(path) || len(InspectPath(filepath.Dir(path))) != 0 {
		return "", "unsafe_path"
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || len(InspectPath(filepath.Dir(real))) != 0 {
		return "", "unsafe_path"
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0002 != 0 {
		return "", "unsafe_path"
	}
	return real, ""
}

func runGH(ctx context.Context, path, route string) (ghOutput, error) {
	cmd := exec.CommandContext(ctx, path, "api", "--hostname", "github.com", "--include", route)
	// Setting GH_HOST can bypass gh's login check even with an empty configuration.
	cmd.Env = append(os.Environ(), "GH_HOST=", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_FORCE_TTY=", "GH_DEBUG=", "NO_COLOR=1", "SITI_EVAL_FILE=")
	cmd.WaitDelay = time.Second
	var output ghOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if err != nil && ctx.Err() != nil {
		return output, ctx.Err()
	}
	return output, err
}

// Retry only a timed-out read without any output. Never repeat a received HTTP response.
func readGH(ctx context.Context, run func(context.Context) (ghOutput, error)) (ghOutput, error) {
	first, cancel := context.WithTimeout(ctx, githubTimeout)
	output, err := run(first)
	cancel()
	if len(output) != 0 || !errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
		return output, err
	}
	retry, cancel := context.WithTimeout(ctx, ghRetryTimeout)
	defer cancel()
	return run(retry)
}

// A nil response permits a public request. Never extract a token or probe login separately.
func ghAPI(ctx context.Context, route string) (*http.Response, string, error) {
	path, reason := ghPath()
	if path == "" {
		return nil, reason, nil
	}
	output, err := readGH(ctx, func(attempt context.Context) (ghOutput, error) {
		return runGH(attempt, path, route)
	})
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return nil, "unknown", err
	}
	var exit *exec.ExitError
	if len(output) == 0 && errors.As(err, &exit) && exit.ExitCode() == 4 {
		return nil, "not_logged_in", nil
	}
	resp, parseErr := http.ReadResponse(bufio.NewReader(bytes.NewReader(output)), nil)
	if parseErr != nil {
		return nil, "unknown", errors.New("gh 查询 GitHub 失败，请检查网络和 gh 登录状态")
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		return nil, "invalid", nil
	}
	if err != nil && resp.StatusCode == http.StatusOK {
		resp.Body.Close()
		return nil, "unknown", errors.New("gh 未能完成 GitHub 查询")
	}
	if resp.StatusCode != http.StatusOK {
		return resp, "unknown", nil
	}
	return resp, "authenticated", nil
}

type githubAccess struct {
	Auth   string `json:"auth"`
	Source string `json:"source"`
}

// With only another host configured, gh can still use github.com's public REST core quota.
func (a *githubAccess) checkCoreLimit(limit int) {
	const anonymousCoreLimit = 60
	if a.Source == "gh" && limit == anonymousCoreLimit {
		a.Auth, a.Source = "not_logged_in", "anonymous"
	}
}

func githubGet(ctx context.Context, route, endpoint string) (*http.Response, githubAccess, error) {
	resp, auth, err := ghAPI(ctx, route)
	access := githubAccess{Auth: auth, Source: "gh"}
	if err != nil || resp != nil {
		if resp != nil && resp.Header.Get("X-RateLimit-Resource") == "core" {
			limit, _ := strconv.Atoi(resp.Header.Get("X-RateLimit-Limit"))
			access.checkCoreLimit(limit)
		}
		return resp, access, err
	}
	access.Source = "anonymous"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, access, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	client := http.Client{Timeout: githubTimeout}
	resp, err = client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, access, ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, access, context.DeadlineExceeded
		}
		return nil, access, errors.New("连接 GitHub 失败，请检查网络")
	}
	return resp, access, nil
}

type GitHubRateLimit struct {
	Source  string
	RetryAt time.Time
}

func (e *GitHubRateLimit) Error() string {
	msg := "GitHub API 已限流"
	if e.Source == "anonymous" {
		msg = "GitHub 匿名 API 已限流，可用 gh auth login --hostname github.com 登录"
	}
	if e.RetryAt.IsZero() {
		return msg + "，请稍后重试"
	}
	return msg + "，请在 " + e.RetryAt.Local().Format("2006-01-02 15:04:05 MST") + " 后重试"
}

func githubError(resp *http.Response, source string) error {
	status := resp.StatusCode
	failure := fmt.Errorf("GitHub 返回 HTTP %d", status)
	if status != http.StatusForbidden && status != http.StatusTooManyRequests {
		return failure
	}
	retry := resp.Header.Get("Retry-After")
	exhausted := resp.Header.Get("X-RateLimit-Remaining") == "0"
	// A normal 403 may be a permission error. Secondary limits can omit all timing headers.
	if status == http.StatusForbidden && !exhausted && retry == "" {
		var body struct{ Message string }
		if json.NewDecoder(io.LimitReader(resp.Body, 16<<10)).Decode(&body) != nil || !strings.Contains(strings.ToLower(body.Message), "rate limit") {
			return failure
		}
	}

	limit := &GitHubRateLimit{Source: source}
	if seconds, err := strconv.ParseUint(retry, 10, 32); err == nil {
		limit.RetryAt = time.Now().Add(time.Duration(seconds) * time.Second)
	} else if at, err := http.ParseTime(retry); err == nil {
		limit.RetryAt = at
	}
	if exhausted {
		epoch, err := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64)
		at := time.Unix(epoch, 0).UTC()
		if err == nil && epoch > 0 && at.After(limit.RetryAt) && at.Year() <= 9999 {
			limit.RetryAt = at
		}
	}
	return limit
}
