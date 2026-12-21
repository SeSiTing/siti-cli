package tools

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"
)

type GitHubStatus struct {
	githubAccess
	Core    *GitHubQuota `json:"core,omitempty"`
	RetryAt time.Time    `json:"retry_at,omitzero"`
}

type GitHubQuota struct {
	Limit     int       `json:"limit"`
	Remaining int       `json:"remaining"`
	ResetAt   time.Time `json:"reset_at"`
}

func coreQuota(limit, remaining int, reset int64) *GitHubQuota {
	if limit <= 0 || remaining < 0 || remaining > limit || reset <= 0 || reset > 253402300799 {
		return nil
	}
	return &GitHubQuota{Limit: limit, Remaining: remaining, ResetAt: time.Unix(reset, 0).UTC()}
}

// GitHub treats the response headers as authoritative for the current resource.
func headerQuota(h http.Header) *GitHubQuota {
	if resource := h.Get("X-RateLimit-Resource"); resource != "" && resource != "core" {
		return nil
	}
	limit, e1 := strconv.Atoi(h.Get("X-RateLimit-Limit"))
	left, e2 := strconv.Atoi(h.Get("X-RateLimit-Remaining"))
	reset, e3 := strconv.ParseInt(h.Get("X-RateLimit-Reset"), 10, 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return nil
	}
	return coreQuota(limit, left, reset)
}

func bodyQuota(r io.Reader) *GitHubQuota {
	var data struct {
		Resources struct {
			Core struct {
				Limit     int
				Remaining *int
				Reset     int64
			}
		}
	}
	const maxBytes = 64 << 10
	b, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil || len(b) > maxBytes || json.Unmarshal(b, &data) != nil {
		return nil
	}
	q := data.Resources.Core
	if q.Remaining == nil {
		return nil
	}
	return coreQuota(q.Limit, *q.Remaining, q.Reset)
}

func CheckGitHub(ctx context.Context) (GitHubStatus, error) {
	return checkGitHub(ctx, "https://api.github.com/rate_limit")
}

func checkGitHub(ctx context.Context, endpoint string) (GitHubStatus, error) {
	ctx, cancel := context.WithTimeout(ctx, githubTimeout+ghRetryTimeout)
	defer cancel()
	resp, access, err := githubGet(ctx, "rate_limit", endpoint)
	result := GitHubStatus{githubAccess: access}
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	result.Core = headerQuota(resp.Header)
	if resp.StatusCode != http.StatusOK {
		err := githubError(resp, access.Source)
		var limited *GitHubRateLimit
		if errors.As(err, &limited) {
			result.RetryAt = limited.RetryAt.UTC().Truncate(time.Second)
		}
		return result, err
	}
	if result.Core == nil {
		result.Core = bodyQuota(resp.Body)
	}
	if result.Core == nil {
		if result.Source == "gh" {
			result.Auth = "unknown"
		}
		return result, errors.New("无法识别 GitHub REST core 额度")
	}
	result.checkCoreLimit(result.Core.Limit)
	if result.Core.Remaining == 0 {
		result.RetryAt = result.Core.ResetAt
	}
	return result, nil
}
