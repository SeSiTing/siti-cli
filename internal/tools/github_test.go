package tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func fakeGitHubCLI(t *testing.T, output string, code int) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("TRACE", filepath.Join(dir, "calls"))
	t.Setenv("RESULT", output)
	t.Setenv("CODE", fmt.Sprint(code))
	t.Setenv("GH_HOST", "example.invalid")
	t.Setenv("GH_DEBUG", "api")
	t.Setenv("SITI_EVAL_FILE", "must-not-be-inherited")
	script := `#!/bin/sh
echo "$@" >> "$TRACE"
test "$GH_PROMPT_DISABLED" = 1 && test "$GH_NO_UPDATE_NOTIFIER" = 1 &&
test -z "$GH_HOST" && test -z "$GH_DEBUG" && test -z "$SITI_EVAL_FILE" &&
test "$GH_CONFIG_DIR/gh" = "$0" || exit 55
echo private-diagnostic >&2
printf '%s' "$RESULT"
exit "$CODE"
`
	// Use the canonical directory even on platforms where /var is a symlink.
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GH_CONFIG_DIR", real)
	path := filepath.Join(real, "gh")
	if err := os.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReleaseSource(t *testing.T) {
	const good = "HTTP/2.0 200 OK\r\nContent-Type: application/json\r\n\r\n" + `{"tag_name":"v2.0.11","body":"note\u001b"}`
	for _, tc := range []struct {
		name, response string
		exit           int
		source         string
		public         int32
	}{
		{"logged in", good, 0, "gh", 0},
		{"other host only", strings.Replace(good, "Content-Type", "X-RateLimit-Resource: core\r\nX-RateLimit-Limit: 60\r\nContent-Type", 1), 0, "anonymous", 0},
		{"not logged in", "", 4, "anonymous", 1},
		{"expired login", "HTTP/2.0 401 Unauthorized\r\n\r\n{}", 1, "anonymous", 1},
		{"not installed", "", 0, "anonymous", 1},
		{"unsafe executable", good, 0, "anonymous", 1},
		{"unsafe directory", good, 0, "anonymous", 1},
		{"other failure", "private-diagnostic", 1, "", 0},
		{"failed with valid body", good, 1, "", 0},
		{"invalid response", "HTTP/1.1 200 OK\r\n\r\nprivate-diagnostic", 0, "", 0},
		{"draft", "HTTP/1.1 200 OK\r\n\r\n" + `{"tag_name":"v2.1.0","draft":true}`, 0, "", 0},
		{"not authorized", "HTTP/1.1 403 Forbidden\r\n\r\n" + `{"message":"private-diagnostic"}`, 1, "", 0},
		{"rate limited", "HTTP/2.0 403 Forbidden\r\nX-RateLimit-Remaining: 0\r\nX-RateLimit-Reset: 2000000000\r\n\r\n{}", 1, "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := fakeGitHubCLI(t, tc.response, tc.exit)
			var err error
			switch tc.name {
			case "not installed":
				err = os.Remove(path)
			case "unsafe executable":
				err = os.Chmod(path, 0777)
			case "unsafe directory":
				err = os.Chmod(filepath.Dir(path), 0777)
			}
			if err != nil {
				t.Fatal(err)
			}
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Method != http.MethodGet || r.Header.Get("Authorization") != "" || r.Header.Get("Accept") != "application/vnd.github+json" {
					t.Error("unexpected public request")
				}
				io.WriteString(w, `{"tag_name":"v2.0.11","body":"note\u001b"}`)
			}))
			defer srv.Close()
			got, err := latest(t.Context(), srv.URL, "v2.0.9")
			if calls.Load() != tc.public || got.Source != tc.source || (err == nil) != (tc.source != "") {
				t.Fatalf("got %+v, %v, public=%d", got, err, calls.Load())
			}
			if err == nil && (!got.Available || got.Latest != "2.0.11" || got.Notes != "note") {
				t.Fatal(got)
			}
			if err != nil && strings.Contains(err.Error(), "private-diagnostic") {
				t.Fatal("raw diagnostics escaped")
			}
			var limit *GitHubRateLimit
			if errors.As(err, &limit) != (tc.name == "rate limited") {
				t.Fatal(err)
			}
			if limit != nil && (limit.Source != "gh" || limit.RetryAt.Unix() != 2000000000) {
				t.Fatal(limit)
			}
			trace, _ := os.ReadFile(os.Getenv("TRACE"))
			expected := "api --hostname github.com --include repos/SeSiTing/siti-cli/releases/latest\n"
			if tc.name == "not installed" || strings.HasPrefix(tc.name, "unsafe ") {
				expected = ""
			}
			if string(trace) != expected {
				t.Fatalf("gh calls %q", trace)
			}
		})
	}
}

func TestAnonymousLimit(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		name                          string
		status                        int
		remaining, reset, retry, body string
		wantLimit                     bool
	}{
		{"primary", 403, "0", "2000000000", "", "", true},
		{"retry seconds", 429, "23", "", "180", "", true},
		{"retry date", 403, "", "", "Wed, 18 May 2033 03:33:20 GMT", "", true},
		{"secondary", 403, "5", "", "", `{"message":"You have exceeded a secondary rate limit."}`, true},
		{"malformed headers", 429, "0", "invalid", "invalid", "", true},
		{"permission only", 403, "42", "2000000000", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("X-RateLimit-Remaining", tc.remaining)
				w.Header().Set("X-RateLimit-Reset", tc.reset)
				w.Header().Set("Retry-After", tc.retry)
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			start := time.Now()
			_, err := latest(t.Context(), srv.URL, "1.2.3")
			var limit *GitHubRateLimit
			if err == nil || calls.Load() != 1 || errors.As(err, &limit) != tc.wantLimit {
				t.Fatal(err, calls.Load())
			}
			if limit == nil {
				return
			}
			if limit.Source != "anonymous" || !strings.Contains(limit.Error(), "gh auth login") {
				t.Fatal(err)
			}
			switch tc.name {
			case "primary", "retry date":
				if limit.RetryAt.Unix() != 2000000000 {
					t.Fatal(limit)
				}
			case "retry seconds":
				if limit.RetryAt.Before(start.Add(180*time.Second)) || limit.RetryAt.After(time.Now().Add(180*time.Second)) {
					t.Fatal(limit)
				}
			default:
				if !limit.RetryAt.IsZero() {
					t.Fatal(limit)
				}
			}
		})
	}
}

func TestGHBounds(t *testing.T) {
	p := fakeGitHubCLI(t, "", 0)
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexec /bin/sleep 15\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Millisecond)
	defer cancel()
	if _, err := LatestRelease(ctx, "1.0.0"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	var out ghOutput
	if _, err := out.Write(make([]byte, maxReleaseBytes+(64<<10)+1)); err == nil || len(out) > 0 {
		t.Fatal("unbounded gh output")
	}
}

func TestGHTimeoutRetry(t *testing.T) {
	for _, tc := range []struct {
		name            string
		stalls          int
		partial         bool
		budget, elapsed time.Duration
		calls           int
	}{
		{"first try", 0, false, time.Minute, 0, 1},
		{"reconnect", 1, false, time.Minute, 10 * time.Second, 2},
		{"stalled twice", 2, false, time.Minute, 15 * time.Second, 2},
		{"partial response", 1, true, time.Minute, 10 * time.Second, 1},
		{"caller expired", 1, false, time.Second, time.Second, 1},
		{"short second attempt", 2, false, 11 * time.Second, 11 * time.Second, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), tc.budget)
				defer cancel()
				start := time.Now()
				calls := 0
				out, err := readGH(ctx, func(attempt context.Context) (ghOutput, error) {
					calls++
					if calls > tc.stalls {
						return ghOutput("ok"), nil
					}
					<-attempt.Done()
					if tc.partial {
						return ghOutput("HTTP/2.0 429"), attempt.Err()
					}
					return nil, attempt.Err()
				})
				if calls != tc.calls || time.Since(start) != tc.elapsed {
					t.Fatalf("calls=%d elapsed=%v", calls, time.Since(start))
				}
				if tc.stalls < tc.calls {
					if err != nil || string(out) != "ok" {
						t.Fatal(string(out), err)
					}
				} else if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatal(err)
				}
			})
		})
	}
}
