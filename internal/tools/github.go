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

// Leave room for the response headers printed by gh api --include.
type ghOutput []byte

func (b *ghOutput) Write(p []byte) (int, error) {
	if len(*b)+len(p) > maxReleaseBytes+(64<<10) {
		return 0, io.ErrShortBuffer
	}
	*b = append(*b, p...)
	return len(p), nil
}

func ghPath() string {
	path, err := exec.LookPath("gh")
	if err != nil || !filepath.IsAbs(path) || len(InspectPath(filepath.Dir(path))) != 0 {
		return ""
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil || len(InspectPath(filepath.Dir(real))) != 0 {
		return ""
	}
	info, err := os.Stat(real)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0002 != 0 {
		return ""
	}
	return real
}

// A nil response permits a public request. Never extract a token or probe login separately.
func ghRelease(ctx context.Context) (*http.Response, error) {
	path := ghPath()
	if path == "" {
		return nil, nil
	}
	cmd := exec.CommandContext(ctx, path, "api", "--hostname", "github.com", "--include", releasePath)
	cmd.Env = append(os.Environ(), "GH_HOST=github.com", "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_FORCE_TTY=", "GH_DEBUG=", "NO_COLOR=1", "SITI_EVAL_FILE=")
	cmd.WaitDelay = time.Second
	var output ghOutput
	cmd.Stdout = &output
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var exit *exec.ExitError
	if len(output) == 0 && errors.As(err, &exit) && exit.ExitCode() == 4 {
		return nil, nil
	}
	resp, parseErr := http.ReadResponse(bufio.NewReader(bytes.NewReader(output)), nil)
	if parseErr != nil {
		return nil, errors.New("gh 查询 GitHub 失败，请检查网络和 gh 登录状态")
	}
	if resp.StatusCode == http.StatusUnauthorized {
		resp.Body.Close()
		return nil, nil
	}
	if err != nil && resp.StatusCode == http.StatusOK {
		resp.Body.Close()
		return nil, errors.New("gh 未能完成 GitHub 版本查询")
	}
	return resp, nil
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

func releaseError(resp *http.Response, source string) error {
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
