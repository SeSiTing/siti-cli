package main

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func executable(t *testing.T, path, script string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestCLI(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "siti")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	t.Run("studio", func(t *testing.T) {
		home := t.TempDir()
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		go func() {
			for {
				c, e := l.Accept()
				if e != nil {
					return
				}
				_, _ = c.Write([]byte("SSH-2.0-test\r\n"))
				c.Close()
			}
		}()
		executable(t, filepath.Join(home, "ssh"), `
echo "$*" >> "$HOME/calls"
case "$1" in
 -G) test "$2" = mac-studio-ts || exit 1
     echo hostname 127.0.0.1; echo port "$PORT";;
 -M) : > "$6";;
 -S) test -f "$2" || exit 1;;
 -o) echo "$*";;
 *) exit 9;;
esac`)
		run := func(code int, match string, args ...string) {
			t.Helper()
			c := exec.Command(binary, args...)
			c.Env = []string{"PATH=" + home, "HOME=" + home, "PORT=" + strconv.Itoa(l.Addr().(*net.TCPAddr).Port)}
			out, _ := c.CombinedOutput()
			if c.ProcessState.ExitCode() != code || !strings.Contains(string(out), match) {
				t.Fatalf("%v exit %d: %s", args, c.ProcessState.ExitCode(), out)
			}
		}
		run(0, `"target":"auto"`, "tunnel", "up", "studio", "--dry-run", "--json")
		run(0, `"target":"mac-studio-ts"`, "tunnel", "up", "studio", "--via", "tailscale", "--dry-run", "--json")
		run(2, "--via", "ssh", "studio", "--via", "other")
		run(2, "studio", "tunnel", "up", "other", "--via", "auto")
		if _, e := os.Stat(filepath.Join(home, "calls")); !os.IsNotExist(e) {
			t.Fatal("preview or invalid arguments invoked ssh")
		}
		run(0, "StrictHostKeyChecking=yes mac-studio", "ssh", "studio", "--via", "feilian")
		run(0, "StrictHostKeyChecking=yes mac-studio-ts", "ssh", "studio", "--via", "tailscale")
		run(0, `"target":"mac-studio-ts"`, "ssh", "studio", "--check", "--json")
		run(0, "StrictHostKeyChecking=yes mac-studio-ts", "ssh", "studio")
		run(1, "SSH", "ssh", "studio", "--check", "--via", "feilian")
		run(0, "mac-studio-ts", "tunnel", "up", "studio")
		run(0, "mac-studio-ts", "tunnel", "status", "studio")
		run(0, "已在运行", "tunnel", "up", "studio")
		run(1, "down studio", "tunnel", "up", "studio", "--via", "feilian")
		run(0, "已关闭", "tunnel", "down", "studio")
		run(0, "mac-studio\n", "tunnel", "up", "studio", "--via", "feilian")
		run(0, "已关闭", "tunnel", "down", "studio")
	})
	t.Run("github-release", func(t *testing.T) {
		home := t.TempDir()
		trace := filepath.Join(home, "calls")
		executable(t, filepath.Join(home, "gh"), `
echo "$*" >> "$HOME/calls"
echo private-diagnostic >&2
case "$CASE" in
  ok) printf 'HTTP/2.0 200 OK\r\nContent-Type: application/json\r\n\r\n{"tag_name":"v3.4.5","body":"notes"}';;
  limit) printf 'HTTP/2.0 403 Forbidden\r\nX-RateLimit-Remaining: 0\r\nX-RateLimit-Reset: 2000000000\r\n\r\n{"message":"private-details"}'; exit 1;;
esac`)
		run := func(mode string, want int, args ...string) (string, string) {
			t.Helper()
			c := exec.Command(binary, args...)
			c.Env = []string{"HOME=" + home, "PATH=" + home, "CASE=" + mode, "HTTPS_PROXY=http://127.0.0.1:1"}
			var stderr strings.Builder
			c.Stderr = &stderr
			out, err := c.Output()
			if c.ProcessState == nil || c.ProcessState.ExitCode() != want || strings.Contains(string(out)+stderr.String(), "private-") {
				t.Fatalf("%v: %v", args, err)
			}
			return string(out), stderr.String()
		}
		run("ok", 0, "--version")
		run("ok", 0, "version")
		offline, _ := run("ok", 0, "version", "--json")
		if !json.Valid([]byte(offline)) || strings.Contains(offline, "source") {
			t.Fatal(offline)
		}
		if _, err := os.Stat(trace); !os.IsNotExist(err) {
			t.Fatal("offline version invoked gh")
		}
		success, errout := run("ok", 0, "version", "--check", "--json")
		if !json.Valid([]byte(success)) || !strings.Contains(success, `"source":"gh"`) || !strings.Contains(success, `"latest":"3.4.5"`) || errout != "" {
			t.Fatal(success, errout)
		}
		out, errout := run("limit", 1, "version", "--check", "--json")
		var failure struct {
			Code, Source string
			RetryAt      string `json:"retry_at"`
			ExitCode     int    `json:"exit_code"`
		}
		if out != "" || json.Unmarshal([]byte(errout), &failure) != nil || failure.Code != "github_rate_limited" || failure.Source != "gh" || failure.RetryAt != "2033-05-18T03:33:20Z" || failure.ExitCode != 1 {
			t.Fatal(out, errout)
		}
		out, errout = run("limit", 1, "version", "--check")
		if out != "" || !strings.Contains(errout, "限流") || !strings.Contains(errout, "重试") {
			t.Fatal(out, errout)
		}
		calls, err := os.ReadFile(trace)
		if err != nil || strings.Count(string(calls), "\n") != 3 {
			t.Fatal("unexpected gh calls", err)
		}
	})
	t.Run("github-doctor", func(t *testing.T) {
		home := t.TempDir()
		trace := filepath.Join(home, "calls")
		executable(t, filepath.Join(home, "gh"), `
echo "$*" >> "$HOME/calls"
echo private-diagnostic >&2
test -z "$GH_HOST" && test -z "$GH_DEBUG" || exit 2
case "$CASE" in
  limit) printf 'HTTP/2.0 429 Too Many Requests\r\nRetry-After: Wed, 18 May 2033 03:33:20 GMT\r\n\r\nprivate-diagnostic'; exit 1;;
  bad) printf 'HTTP/2.0 200 OK\r\n\r\nprivate-diagnostic';;
  *) printf 'HTTP/2.0 200 OK\r\n\r\n{"resources":{"core":{"limit":5000,"remaining":%s,"reset":2000000000}}}' "$CASE";;
esac`)
		run := func(mode string, want int, args ...string) string {
			t.Helper()
			c := exec.Command(binary, append([]string{"doctor"}, args...)...)
			c.Env = []string{"HOME=" + home, "PATH=" + home + ":/usr/bin:/bin:/usr/sbin:/sbin", "CASE=" + mode, "GH_HOST=other.invalid", "GH_DEBUG=api", "TZ=UTC"}
			if slices.Contains(args, "--github") {
				c.Env = append(c.Env, "HTTPS_PROXY=http://127.0.0.1:1")
			}
			var stderr strings.Builder
			c.Stderr = &stderr
			out, err := c.Output()
			if c.ProcessState == nil || c.ProcessState.ExitCode() != want || strings.Contains(string(out)+stderr.String(), "private-") || want == 0 && stderr.Len() != 0 {
				t.Fatalf("%v: %v", args, err)
			}
			if want == 2 && !strings.Contains(stderr.String(), "invalid_arguments") {
				t.Fatal(stderr.String())
			}
			return string(out)
		}
		for _, args := range [][]string{{"--json"}, {"--tools", "--json"}} {
			out := run("123", 0, args...)
			if !strings.Contains(out, `"offline":true`) || !strings.Contains(out, `"id":"tools.gh"`) || strings.Contains(out, `"github":{`) {
				t.Fatal(out)
			}
		}
		run("123", 2, "--github", "--compare", "baseline", "--json")
		if _, err := os.Stat(trace); !os.IsNotExist(err) {
			t.Fatal("unexpected gh request")
		}
		out := run("123", 0, "--github", "--strict", "--json")
		var result struct {
			Offline *bool
			Status  string
			Checks  []struct{ ID, Status string }
			GitHub  struct {
				Source, Auth string
				Core         struct {
					Limit, Remaining int
					ResetAt          string `json:"reset_at"`
				}
			}
		}
		if json.Unmarshal([]byte(out), &result) != nil || result.Offline == nil || *result.Offline || result.Status != "ok" || len(result.Checks) != 2 || result.Checks[0].ID != "github.auth" || result.Checks[1].ID != "github.rate_limit" {
			t.Fatal(out)
		}
		g := result.GitHub
		if g.Auth != "authenticated" || g.Source != "gh" || g.Core.Limit != 5000 || g.Core.Remaining != 123 || g.Core.ResetAt != "2033-05-18T03:33:20Z" {
			t.Fatal(g)
		}
		baseline := filepath.Join(home, "online.json")
		if err := os.WriteFile(baseline, []byte(out), 0600); err != nil {
			t.Fatal(err)
		}
		run("123", 1, "--tools", "--compare", baseline, "--json")
		if out := run("123", 0, "--github", "--tools"); !strings.Contains(out, "tools.gh") || !strings.Contains(out, "gh 已登录") || !strings.Contains(out, "123/5000") || !strings.Contains(out, "重置") {
			t.Fatal(out)
		}
		for _, mode := range []string{"0", "limit", "bad"} {
			out := run(mode, 1, "--github", "--strict", "--json")
			if !json.Valid([]byte(out)) || !strings.Contains(out, `"id":"github.rate_limit","status":"warning"`) || strings.Contains(out, `"retry_at":"2033-05-18T03:33:20Z"`) != (mode != "bad") {
				t.Fatal(out)
			}
		}
		if out := run("0", 0, "--github", "--json"); !strings.Contains(out, `"remaining":0`) {
			t.Fatal(out)
		}
		if calls, err := os.ReadFile(trace); err != nil || string(calls) != strings.Repeat("api --hostname github.com --include rate_limit\n", 6) {
			t.Fatalf("unexpected gh calls %q", calls)
		}
	})
	t.Run("path-permissions", func(t *testing.T) {
		home, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(home, "shared\n\x1b[31m")
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0777); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"git", "scutil", "ps", "ssh", "coder-cli", "bl-ops", "gh"} {
			executable(t, filepath.Join(dir, name), `echo unexpected >> "$HOME/calls"`)
		}
		run := func(want int, args ...string) string {
			t.Helper()
			cmd := exec.Command(binary, append([]string{"doctor"}, args...)...)
			cmd.Env = []string{"HOME=" + home, "PATH=" + dir}
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
				t.Fatalf("%v: %s %v", args, out, err)
			}
			if strings.Contains(string(out), home) || strings.ContainsRune(string(out), '\x1b') {
				t.Fatalf("unexpected home or raw escape: %q", out)
			}
			return string(out)
		}
		text := run(0, "--path")
		if !strings.Contains(text, `0777 "~/shared\n\x1b[31m"`) {
			t.Fatal(text)
		}
		for _, args := range [][]string{{"--json"}, {"--tools", "--integrations", "--json"}, {"--network", "--json"}, {"--github", "--json"}} {
			out := run(0, args...)
			if !json.Valid([]byte(out)) || !strings.Contains(out, `"id":"path.permissions","status":"warning"`) ||
				!strings.Contains(out, `"status":"skipped","value":"unsafe_path"`) {
				t.Fatal(out)
			}
		}
		baseline := run(1, "--path", "--strict", "--json")
		if !json.Valid([]byte(baseline)) || !strings.Contains(baseline, `"id":"path.world_writable.1"`) {
			t.Fatal(baseline)
		}
		if _, err := os.Stat(filepath.Join(home, "calls")); !os.IsNotExist(err) {
			t.Fatal("doctor executed a helper on unsafe PATH")
		}
		if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0777 {
			t.Fatal("doctor changed permissions")
		}
		report := filepath.Join(home, "before.json")
		if err := os.WriteFile(report, []byte(baseline), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0755); err != nil {
			t.Fatal(err)
		}
		after := run(0, "--path", "--strict", "--json")
		if !strings.Contains(after, `"id":"path.permissions","status":"ok"`) || strings.Contains(after, "world_writable") {
			t.Fatal(after)
		}
		diff := run(1, "--path", "--compare", report, "--strict", "--json")
		if !strings.Contains(diff, `"differences":["path.permissions","path.world_writable.1"]`) {
			t.Fatal(diff)
		}
	})
	t.Run("path-links", func(t *testing.T) {
		home, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(home, "bin")
		if err = os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		run := func(want int, args ...string) string {
			t.Helper()
			c := exec.Command(binary, args...)
			c.Env = []string{"HOME=" + home, "PATH=" + dir + ":" + dir}
			out, err := c.Output()
			if c.ProcessState == nil || c.ProcessState.ExitCode() != want {
				t.Fatalf("%v: %s %v", args, out, err)
			}
			return string(out)
		}
		first := filepath.Join(dir, "a\n\x1b[31m")
		second := filepath.Join(dir, "b")
		live := filepath.Join(dir, "live")
		outside := filepath.Join(home, "outside")
		for path, target := range map[string]string{first: "../gone", second: "missing", live: binary, outside: "gone"} {
			if err = os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
		}
		text := run(0, "doctor", "--path")
		if strings.Contains(text, home) || strings.ContainsRune(text, '\x1b') || !strings.Contains(text, `"~/bin/a\n\x1b[31m"`) {
			t.Fatal(text)
		}
		for _, args := range [][]string{{"doctor", "--tools", "--json"}, {"doctor", "--path", "--json"}} {
			out := run(0, args...)
			if !json.Valid([]byte(out)) || !strings.Contains(out, `"id":"path.broken_link.1","status":"warning"`) || !strings.Contains(out, `"id":"path.permissions","status":"ok"`) || strings.Contains(out, "unsafe_path") {
				t.Fatal(out)
			}
		}
		before := run(1, "doctor", "--path", "--strict", "--json")
		baseline := filepath.Join(home, "before.json")
		if err = os.WriteFile(baseline, []byte(before), 0600); err != nil {
			t.Fatal(err)
		}
		clean := func(code int, extra ...string) string {
			t.Helper()
			return run(code, append([]string{"tools", "clean-links", "--json"}, extra...)...)
		}
		preview := clean(0)
		if clean(0, "--dry-run") != preview || !strings.Contains(preview, `"planned":2`) || !strings.Contains(preview, `"dry_run":true`) {
			t.Fatal(preview)
		}
		clean(2, "--dry-run", "--apply")
		for _, bad := range []string{outside, live, "b"} {
			clean(1, "--apply", first, bad)
		}
		if _, err = os.Stat(filepath.Join(home, ".siti")); !os.IsNotExist(err) {
			t.Fatal("preview or rejected selection created backup")
		}
		if _, err = os.Readlink(first); err != nil {
			t.Fatal(err)
		}
		out := clean(0, "--apply", second)
		var result struct {
			Planned, Moved int
			Items          []struct{ Path, Backup string }
		}
		if json.Unmarshal([]byte(out), &result) != nil || result.Planned != 1 || result.Moved != 1 || len(result.Items) != 1 || result.Items[0].Path != second {
			t.Fatal(out)
		}
		if dest, err := os.Readlink(result.Items[0].Backup); err != nil || dest != "missing" {
			t.Fatal("wrong backup", out)
		}
		if _, err = os.Readlink(first); err != nil {
			t.Fatal("non-selected link moved", err)
		}
		if out = clean(0, "--apply"); !strings.Contains(out, `"moved":1`) {
			t.Fatal(out)
		}
		if out = clean(0, "--apply"); !strings.Contains(out, `"moved":0`) {
			t.Fatal(out)
		}
		for _, keep := range []string{outside, live} {
			if _, err = os.Readlink(keep); err != nil {
				t.Fatal(err)
			}
		}
		if out = run(0, "doctor", "--path", "--strict", "--json"); !strings.Contains(out, `"id":"path.links","status":"ok"`) {
			t.Fatal(out)
		}
		diff := run(1, "doctor", "--path", "--strict", "--json", "--compare", baseline)
		if !strings.Contains(diff, `"differences":["path.broken_link.1","path.broken_link.2","path.links"]`) {
			t.Fatal(diff)
		}
	})
	t.Run("upgrade", func(t *testing.T) {
		home := t.TempDir()
		log := filepath.Join(home, "log")
		for _, name := range []string{"brew", "npm", "uv", "git", "bl-ops", "coder-cli"} {
			executable(t, filepath.Join(home, name), `name=`+name+`
echo "$name $*" >> "$HOME/log"
case "$name $*" in
 "brew outdated --formula SeSiTing/tap/siti-cli") echo "siti-cli";exit 1;;
 "brew outdated --json=v2 --greedy") echo '{"formulae":[{"name":"siti-cli","installed_versions":["1"],"current_version":"2"},{"name":"sample","installed_versions":["1"],"current_version":"2"}],"casks":[]}';;
 "git config "*) exit 1;;
 "git -C "*) echo 123;;
 "brew update") exit 0;;
 "brew upgrade "*) exit 17;;
 "npm outdated -g --json") echo '{"@test/tool":{"current":"1","wanted":"2","latest":"3"}}'; exit 1;;
 "npm update "*) exit 12;;
 *" update --check") echo '{"current":"0.1.0","latest":"0.1.2","update_available":true}';;
 *) exit 99;;
esac`)
		}
		run := func(want int, method string, args ...string) string {
			t.Helper()
			c := exec.Command(binary, append(args, "--json")...)
			c.Env = []string{"PATH=" + home, "HOME=" + home, "INSTALL_METHOD=" + method}
			out, err := c.Output()
			var e *exec.ExitError
			code := 0
			if errors.As(err, &e) {
				code = e.ExitCode()
			}
			if code != want || !json.Valid(out) {
				t.Fatalf("%v want %d, got %d, %s %v", args, want, code, out, err)
			}
			return string(out)
		}
		filtered := run(0, "", "upgrade", "--brew", "--npm", "--exclude", "brew:sample,npm:@test/tool", "--dry-run")
		if strings.Contains(filtered, `"packages":`) || strings.Count(filtered, `"status":"skipped"`) != 2 {
			t.Fatal(filtered)
		}
		cleanup := run(0, "", "upgrade", "--brew", "--dry-run", "--cleanup")
		if !strings.Contains(cleanup, `"cleanup":true`) {
			t.Fatal(cleanup)
		}
		plan := run(0, "homebrew", "upgrade", "--all", "--dry-run")
		if strings.Count(plan, `"status":"planned"`) != 5 || !strings.Contains(plan, `"latest":"2"`) {
			t.Fatal(plan)
		}
		run(0, "standalone", "upgrade", "--self", "--dry-run")
		run(0, "", "brew", "up", "--dry-run")
		calls, _ := os.ReadFile(log)
		for _, line := range strings.Split(strings.TrimSpace(string(calls)), "\n") {
			if !strings.Contains(line, "outdated") && !strings.HasSuffix(line, "update --check") && !strings.HasSuffix(line, "rev-parse HEAD") {
				t.Fatal("unexpected preview call:", line)
			}
		}
		if _, err := os.Stat(filepath.Join(home, ".siti")); !os.IsNotExist(err) {
			t.Fatal("preview modified state")
		}
		result := run(1, "", "upgrade", "--brew", "--npm", "--tools")
		if strings.Count(result, `"status":"failed"`) != 4 {
			t.Fatal(result)
		}
		calls, _ = os.ReadFile(log)
		if strings.Contains(string(calls), "uv ") || strings.Contains(string(calls), "cleanup") || strings.Contains(string(calls), "autoremove") || strings.Contains(string(calls), "upgrade --formula siti-cli") {
			t.Fatal(string(calls))
		}
		retry := run(0, "", "upgrade", "--only-failed", "--exclude", "brew,npm", "--dry-run")
		if strings.Count(retry, `"status":"planned"`) != 2 {
			t.Fatal(retry)
		}
		run(1, "", "upgrade", "--only-failed", "--exclude", "brew,npm")
		retry = run(0, "", "upgrade", "--only-failed", "--dry-run")
		if strings.Count(retry, `"status":"planned"`) != 4 {
			t.Fatal(retry)
		}
		managed := filepath.Join(home, "Cellar", "bl-ops")
		if err := os.MkdirAll(filepath.Dir(managed), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(home, "bl-ops"), managed); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(managed, filepath.Join(home, "bl-ops")); err != nil {
			t.Fatal(err)
		}
		preview := run(0, "", "upgrade", "--tools", "--dry-run")
		if !strings.Contains(preview, "managed_externally") {
			t.Fatal(preview)
		}
		run(1, "", "upgrade", "--bl-ops", "--dry-run")
	})
	t.Run("upgrade-success", func(t *testing.T) {
		home := t.TempDir()
		for _, name := range []string{"brew", "npm", "git"} {
			executable(t, filepath.Join(home, name), `name=`+name+`
echo "$name $*" >> "$HOME/log"
case "$name $*" in
"git config "*) exit 1;;
"brew update") exit 0;;
"brew outdated --formula SeSiTing/tap/siti-cli")
   if [ -f "$HOME/self" ] && [ ! -f "$HOME/self-up" ]; then echo siti-cli;exit 1;fi;;
"brew upgrade SeSiTing/tap/siti-cli") : >"$HOME/self-up";;
"brew outdated --json=v2 --greedy")
   if [ -f "$HOME/formula" ];then echo '{"formulae":[],"casks":[]}'
   else echo '{"formulae":[{"name":"held","installed_versions":["1"],"current_version":"2","pinned":true},{"name":"sample","installed_versions":["1"],"current_version":"2"}],"casks":[]}'
   fi;;
"brew upgrade --formula sample") test "$HOMEBREW_NO_INSTALL_CLEANUP" = 1 || exit 9; : >"$HOME/formula";;
"brew autoremove"|"brew cleanup --prune=all") exit 0;;
"npm outdated -g --json")
   if [ -f "$HOME/npm-up" ];then echo '{}'
   else echo '{"@scope/pkg":{"current":"1","wanted":"2","latest":"3"}}';exit 1
   fi;;
"npm update -g -- @scope/pkg") : >"$HOME/npm-up";;
*) exit 99;;
esac`)
		}
		run := func(extra ...string) string {
			t.Helper()
			c := exec.Command(binary, append([]string{"upgrade", "--json"}, extra...)...)
			c.Env = []string{"HOME=" + home, "PATH=" + home}
			b, err := c.Output()
			if err != nil || !json.Valid(b) {
				t.Fatalf("upgrade %v: %v %s", extra, err, b)
			}
			return string(b)
		}
		result := run()
		calls, _ := os.ReadFile(filepath.Join(home, "log"))
		if strings.Count(string(calls), "brew update\n") != 1 || strings.Contains(string(calls), "held") || strings.Contains(string(calls), "cleanup") || strings.Contains(string(calls), "autoremove") || strings.Count(result, `"status":"updated"`) != 2 {
			t.Fatal(result, string(calls))
		}
		if err := os.Remove(filepath.Join(home, "formula")); err != nil {
			t.Fatal(err)
		}
		run("--brew", "--cleanup")
		calls, _ = os.ReadFile(filepath.Join(home, "log"))
		if !strings.Contains(string(calls), "brew autoremove\nbrew cleanup --prune=all\n") {
			t.Fatal(string(calls))
		}
		if err := os.WriteFile(filepath.Join(home, "self"), nil, 0600); err != nil {
			t.Fatal(err)
		}
		result = run()
		if !strings.Contains(result, `"restart_required":true`) || !strings.Contains(result, `"deferred_targets":["brew","npm"]`) {
			t.Fatal(result)
		}
	})
	t.Run("json-error", func(t *testing.T) {
		for _, tc := range []struct {
			args string
			code int
		}{{"version extra --json", 2}, {"port kill --yes --json", 1}, {"version --secret=redact-me --json", 2}, {"schema redact-me", 1}, {"ai switch redact-me --json", 1}} {
			c := exec.Command(binary, strings.Fields(tc.args)...)
			c.Env = []string{"HOME=" + t.TempDir(), "PATH=" + t.TempDir()}
			out, err := c.Output()
			var e *exec.ExitError
			var message struct {
				Code string
				Exit int `json:"exit_code"`
			}
			if !errors.As(err, &e) || len(out) > 0 || e.ExitCode() != tc.code || json.Unmarshal(e.Stderr, &message) != nil || message.Code == "" || message.Exit != tc.code || strings.Contains(string(e.Stderr), "redact-me") {
				t.Fatalf("%s: %v %q %s", tc.args, err, out, e.Stderr)
			}
		}
	})
	t.Run("logs", func(t *testing.T) {
		d := t.TempDir()
		p := filepath.Join(d, "sample.log")
		if err := os.WriteFile(p, []byte("abc"), 0600); err != nil {
			t.Fatal(err)
		}
		for _, flag := range []string{"--dry-run", "--min-size=1M", "--yes"} {
			c := exec.Command(binary, "logs", "clean", "--json", flag)
			c.Dir = d
			out, err := c.Output()
			if err != nil || !json.Valid(out) {
				t.Fatal(err, string(out))
			}
			_, err = os.Stat(p)
			if os.IsNotExist(err) != (flag == "--yes") {
				t.Fatal(flag, err)
			}
		}
	})
	t.Run("ai-run", func(t *testing.T) {
		home := t.TempDir()
		executable(t, filepath.Join(home, "codex"), `test "$SITI_RUN_API_KEY" = sample_test_key || exit 51
case "$*" in *sample_test_key*) exit 52;; *siti-run*env_key*model=*ping*) exit 10;; *) exit 53;; esac`)
		for _, tc := range []struct {
			code    int
			command string
		}{
			{0, "ai switch ali --dry-run --json"},
			{1, "ai switch ali --json"},
			{0, "ai current --json"},
			{0, "ai list --json"},
			{0, "ai health --provider ali --json"},
			{0, "ai history --json"},
			{1, "ai switch ali --client codex"},
			{10, "run --ai bailian -- codex ping"},
			{1, "run --ai bailian -- codex -c model_providers.siti-run.base_url=other ping"},
			{1, "run --ai bailian -- codex --config=model_provider=other ping"},
			{10, "run --ai bailian -- codex -c model_reasoning_effort=high ping"},
		} {
			c := exec.Command(binary, strings.Fields(tc.command)...)
			c.Env = []string{"PATH=" + home + ":" + dir + ":/usr/bin:/bin", "HOME=" + home, "ALI_API_KEY=sample_test_key", "BAILIAN_API_KEY=sample_test_key", "SITI_WRAPPER=1"}
			out, err := c.Output()
			if c.ProcessState.ExitCode() != tc.code || strings.Contains(string(out), "sample_test_key") || (tc.code == 0 && !json.Valid(out)) {
				t.Fatal(tc.command, c.ProcessState, err, string(out))
			}
		}
		for _, file := range []string{".codex", ".grok", ".local"} {
			if _, err := os.Stat(filepath.Join(home, file)); !os.IsNotExist(err) {
				t.Fatal("unexpected writes", file)
			}
		}
	})
	t.Run("wrapper", func(t *testing.T) {
		for _, shell := range []string{"bash", "zsh", "fish"} {
			t.Run(shell, func(t *testing.T) {
				path, err := exec.LookPath(shell)
				if err != nil {
					t.Skip(shell + " unavailable")
				}
				args := []string{"-c", `set -e; eval "$(siti init ` + shell + `)"; siti proxy on; test -n "$http_proxy"; siti proxy off; test -z "$http_proxy"`}
				args[1] += `
export ALI_API_KEY=dummy BAILIAN_API_KEY=dummy2
siti doctor --ai --json | grep -q '"id":"shell.wrapper","status":"ok","value":"on"'
siti run -- sh -c 'test -z "$SITI_EVAL_FILE"'
mkdir -p "$HOME/.siti/profiles"
echo "proxy: {terminal: off, git: off}
ai: {claude: ali}" > "$HOME/.siti/profiles/office.yaml"
siti profile diff office --json >/dev/null
siti profile apply office --json >/dev/null
test -z "$SITI_PROFILE"
siti run --profile office -- sh -c 'test "$ANTHROPIC_AUTH_TOKEN" = dummy && test "$SITI_RUN_PROFILE" = office'
siti profile apply office --apply --json >/dev/null
test "$SITI_PROFILE" = office
test "$ANTHROPIC_AUTH_TOKEN" = dummy
siti ai clear
siti ai switch ali --dry-run --json >/dev/null
test -z "$ANTHROPIC_BASE_URL"
test ! -e "$HOME/.grok/config.toml"
siti ai switch ali
test "$ANTHROPIC_AUTH_TOKEN" = dummy
test "$SITI_GROK_MODEL_ID" = siti-ali
siti ai switch bailian
test "$ANTHROPIC_AUTH_TOKEN" = dummy2
siti ai rollback --dry-run
test "$ANTHROPIC_AUTH_TOKEN" = dummy2
siti ai rollback
test "$ANTHROPIC_AUTH_TOKEN" = dummy
test "$SITI_GROK_MODEL_ID" = siti-ali
test -z "$(siti ai history --json | grep dummy)"
siti run --proxy on --ai bailian -- sh -c 'test -n "$http_proxy" && test -z "$SITI_EVAL_FILE" && test "$ANTHROPIC_AUTH_TOKEN" = dummy2'
test -z "$http_proxy"
test "$ANTHROPIC_AUTH_TOKEN" = dummy
code=0
siti run -- sh -c 'echo "export UNSAFE=1";exit 10' || code=$?
test "$code" = 10
test -z "$UNSAFE"
siti ai clear
test -z "$ANTHROPIC_AUTH_TOKEN"
test -z "$SITI_GROK_MODEL_ID"
`
				if shell == "zsh" {
					args = append([]string{"-f"}, args...)
				}
				if shell == "fish" {
					args = []string{"--no-config", "-c", "siti init fish | source; and siti proxy on; and test -n \"$http_proxy\"; and siti proxy off; and not set -q http_proxy; and set -gx ALI_API_KEY dummy; and siti doctor --ai --json | grep -q '\"id\":\"shell.wrapper\",\"status\":\"ok\",\"value\":\"on\"'; and siti ai switch ali; and test \"$ANTHROPIC_AUTH_TOKEN\" = dummy; and siti ai rollback; and not set -q ANTHROPIC_AUTH_TOKEN"}
				}
				cmd := exec.Command(path, args...)
				cmd.Env = []string{"PATH=" + dir + ":" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "SHELL=" + path}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("%s: %v %s", shell, err, out)
				}
			})
		}
	})
}
