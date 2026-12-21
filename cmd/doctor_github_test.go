package cmd

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/SeSiTing/siti-cli/internal/tools"
)

func TestGitHubChecks(t *testing.T) {
	for _, tc := range []struct {
		auth, hint string
	}{
		{"authenticated", ""},
		{"not_installed", "安装 gh"},
		{"not_logged_in", "gh auth login"},
		{"invalid", "凭据"},
		{"unsafe_path", "siti tools which gh"},
		{"unknown", "gh auth status"},
	} {
		t.Run(tc.auth, func(t *testing.T) {
			r := report{Status: "ok"}
			g := tools.GitHubStatus{}
			g.Auth, g.Source = tc.auth, "anonymous"
			g.Core = &tools.GitHubQuota{Limit: 60, Remaining: 2, ResetAt: time.Unix(2000000000, 0)}
			var err error
			if tc.auth == "authenticated" {
				g.Source = "gh"
				g.Core.Limit = 5000
				g.Core.Remaining = 0
			} else if tc.auth == "unknown" {
				g.Source, g.Core, err = "gh", nil, context.DeadlineExceeded
			}
			r.githubChecks(g, err)
			auth, quota := r.Checks[0], r.Checks[1]
			if r.Status != "warning" || (auth.Status == "ok") != (tc.hint == "") || !strings.Contains(auth.Suggestion, tc.hint) {
				t.Fatal(r.Checks)
			}
			switch tc.auth {
			case "authenticated":
				if quota.Status != "warning" || !strings.Contains(quota.Value, "0/5000") {
					t.Fatal(quota)
				}
			case "unknown":
				if quota.Status != "warning" || !strings.Contains(quota.Suggestion, "超时") {
					t.Fatal(quota)
				}
			default:
				if quota.Status != "ok" || !strings.Contains(quota.Value, "匿名") || !strings.Contains(quota.Value, "2/60") {
					t.Fatal(quota)
				}
			}
		})
	}
}
