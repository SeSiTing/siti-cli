package tools

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestGitHubQuota(t *testing.T) {
	const ok = "HTTP/2.0 200 OK\r\n"
	const headers = "X-RateLimit-Resource: core\r\nX-RateLimit-Limit: 5000\r\nX-RateLimit-Reset: 2000000000\r\n"
	const public = `{"resources":{"core":{"limit":60,"remaining":7,"reset":2000000000}}}`
	const body = `{"resources":{"core":{"limit":5000,"remaining":120,"reset":2000000000},"search":{"remaining":1}}}`
	for _, tc := range []struct {
		name, reply  string
		exit         int
		auth, source string
		left, calls  int
		wantErr      bool
		retry        int64
	}{
		{"headers win", ok + headers + "X-RateLimit-Remaining: 121\r\n\r\n" + body, 0, "authenticated", "gh", 121, 0, false, 0},
		{"body", ok + "\r\n" + body, 0, "authenticated", "gh", 120, 0, false, 0},
		{"other bucket", ok + strings.Replace(headers, "core", "search", 1) + "X-RateLimit-Remaining: 1\r\n\r\n" + body, 0, "authenticated", "gh", 120, 0, false, 0},
		{"exhausted", ok + headers + "X-RateLimit-Remaining: 0\r\n\r\n{}", 0, "authenticated", "gh", 0, 0, false, 2000000000},
		{"other host", ok + strings.Replace(headers, "5000", "60", 1) + "X-RateLimit-Remaining: 7\r\n\r\n" + public, 0, "not_logged_in", "anonymous", 7, 0, false, 0},
		{"public body", ok + "\r\n" + public, 0, "not_logged_in", "anonymous", 7, 0, false, 0},
		{"signed out", "", 4, "not_logged_in", "anonymous", 7, 1, false, 0},
		{"expired", "HTTP/2.0 401 Unauthorized\r\n\r\n{}", 1, "invalid", "anonymous", 7, 1, false, 0},
		{"missing", "", 0, "not_installed", "anonymous", 7, 1, false, 0},
		{"unsafe", "", 0, "unsafe_path", "anonymous", 7, 1, false, 0},
		{"network", "private-diagnostic", 1, "unknown", "gh", -1, 0, true, 0},
		{"bad data", ok + "\r\nprivate-diagnostic", 0, "unknown", "gh", -1, 0, true, 0},
		{"forbidden", "HTTP/2.0 403 Forbidden\r\n\r\n{}", 1, "unknown", "gh", -1, 0, true, 0},
		{"limited", "HTTP/2.0 403 Forbidden\r\n" + headers + "X-RateLimit-Remaining: 0\r\n\r\n{}", 1, "unknown", "gh", 0, 0, true, 2000000000},
		{"secondary", "HTTP/2.0 429 Too Many Requests\r\nRetry-After: Wed, 18 May 2033 03:33:20 GMT\r\n\r\n{}", 1, "unknown", "gh", -1, 0, true, 2000000000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := fakeGitHubCLI(t, tc.reply, tc.exit)
			if tc.name == "missing" {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "unsafe" {
				if err := os.Chmod(path, 0777); err != nil {
					t.Fatal(err)
				}
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != "GET" || r.URL.Path != "/rate_limit" || r.Header.Get("Authorization") != "" {
					t.Error("unexpected public request")
				}
				io.WriteString(w, public)
			}))
			defer server.Close()
			g, err := checkGitHub(t.Context(), server.URL+"/rate_limit")
			if (err != nil) != tc.wantErr || g.Auth != tc.auth || g.Source != tc.source || int(calls.Load()) != tc.calls {
				t.Fatalf("auth=%s source=%s requests=%d err=%v", g.Auth, g.Source, calls.Load(), err)
			}
			if err != nil && strings.Contains(err.Error(), "private-diagnostic") {
				t.Fatal("unfiltered diagnostic")
			}
			if (g.Core == nil) != (tc.left < 0) || g.Core != nil && (g.Core.Remaining != tc.left || g.Core.ResetAt.Unix() != 2000000000 || g.Core.ResetAt.Location() != time.UTC) {
				t.Fatal(g.Core)
			}
			if g.RetryAt.IsZero() != (tc.retry == 0) || tc.retry != 0 && g.RetryAt.Unix() != tc.retry {
				t.Fatal(g.RetryAt)
			}
			trace, _ := os.ReadFile(os.Getenv("TRACE"))
			want := "api --hostname github.com --include rate_limit\n"
			if tc.name == "missing" || tc.name == "unsafe" {
				want = ""
			}
			if string(trace) != want {
				t.Fatalf("gh calls %q", trace)
			}
		})
	}
}

func TestGitHubQuotaInvalid(t *testing.T) {
	for _, input := range []string{
		`{"limit":5000,"reset":2000000000}`,
		`{"limit":5000,"remaining":null,"reset":2000000000}`,
		`{"limit":5000,"remaining":-1,"reset":2000000000}`,
		`{"limit":1,"remaining":2,"reset":2000000000}`,
		`{"limit":5000,"remaining":2,"reset":999999999999}`,
		`{"limit":5000,"remaining":2}`,
		`{"limit":5000,"remaining":2,"reset":2000000000}` + strings.Repeat(" ", 64<<10),
	} {
		if bodyQuota(strings.NewReader(`{"resources":{"core":`+input+`}}`)) != nil {
			t.Fatal("accepted invalid quota")
		}
	}
}

func TestGitHubQuotaCancellation(t *testing.T) {
	fakeGitHubCLI(t, "", 4)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CheckGitHub(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
