package tools

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var Native = []string{"bl-ops", "coder-cli"}
var Known = []string{"siti", "bl-ops", "coder-cli", "claude", "codex", "grok", "lark-cli", "uv", "brew", "npm", "git", "gh", "ssh", "lsof", "ccusage"}

type Installation struct {
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Path     string   `json:"path,omitempty"`
	Channel  string   `json:"channel"`
	Version  string   `json:"version,omitempty"`
	Shadowed []string `json:"shadowed,omitempty"`
	Update   *Update  `json:"update,omitempty"`
}

type Update struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"update_available"`
}

func Detect(name string) Installation {
	i := Installation{Name: name, Channel: "missing", Status: "not_installed"}
	if name == "" || name == "." || name == ".." || filepath.Base(name) != name {
		return i
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return i
	}
	i.Path = path
	i.Status = "installed"
	i.Channel = "path"
	actual, _ := filepath.EvalSymlinks(path)
	switch {
	case strings.Contains(actual, "/Cellar/") || strings.Contains(actual, "/Caskroom/"):
		i.Channel = "homebrew"
	case strings.Contains(actual, "/node_modules/"):
		i.Channel = "npm"
	case strings.Contains(actual, "/uv/tools/"):
		i.Channel = "uv"
	case slices.Contains(Native, name):
		i.Channel = "native"
	}
	seen := map[string]bool{actual: true}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(d) {
			continue
		}
		p := filepath.Join(d, name)
		real, e := filepath.EvalSymlinks(p)
		if e != nil || seen[real] {
			continue
		}
		if _, e = exec.LookPath(p); e == nil {
			i.Shadowed = append(i.Shadowed, p)
			seen[real] = true
		}
	}
	return i
}

var semver = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var humanVersion = regexp.MustCompile(`\b[0-9]+\.[0-9]+(\.[0-9]+)?\b`)

// Compare validated, numeric X.Y.Z components without machine-size limits.
func newer(candidate, current string) bool {
	left, right := strings.Split(candidate, "."), strings.Split(current, ".")
	for i, a := range left {
		b := right[i]
		if n := cmp.Compare(len(a), len(b)); n != 0 {
			return n > 0
		}
		if a != b {
			return a > b
		}
	}
	return false
}

func output(ctx context.Context, path string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, path, args...)
	c.Env = append(os.Environ(), "HOMEBREW_NO_AUTO_UPDATE=1", "NO_UPDATE_NOTIFIER=1", "SITI_EVAL_FILE=")
	c.WaitDelay = time.Second
	data, err := c.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return data, err
}

func (i *Installation) ReadVersion(ctx context.Context) error {
	if i.Path == "" || !slices.Contains(Known, i.Name) {
		return fmt.Errorf("未找到受支持的工具 %q", i.Name)
	}
	arg := "--version"
	if slices.Contains(Native, i.Name) || i.Name == "siti" {
		arg = "version"
	}
	if i.Name == "lsof" || i.Name == "ssh" {
		return nil
	}
	b, err := output(ctx, i.Path, arg)
	if err != nil {
		return err
	}
	i.Version = humanVersion.FindString(string(b))
	if i.Version == "" && slices.Contains(Native, i.Name) {
		for _, word := range []string{"dev", "local"} {
			if strings.Contains(string(b), word) {
				i.Version = word
				break
			}
		}
	}
	if i.Version == "" {
		return fmt.Errorf("%s 无法识别版本", i.Name)
	}
	return nil
}

func (i *Installation) Check(ctx context.Context) error {
	if !slices.Contains(Native, i.Name) || i.Channel != "native" || i.Path == "" {
		return fmt.Errorf("%s 不支持原生更新（来源 %s）", i.Name, i.Channel)
	}
	b, err := output(ctx, i.Path, "update", "--check")
	if err != nil {
		return fmt.Errorf("%s update --check: %w", i.Name, err)
	}
	var u Update
	var fields map[string]json.RawMessage
	if json.Unmarshal(b, &u) != nil || json.Unmarshal(b, &fields) != nil || !semver.MatchString(u.Current) || !semver.MatchString(u.Latest) ||
		string(fields["update_available"]) != fmt.Sprint(u.Available) || u.Available != (newer(u.Latest, u.Current)) {
		return fmt.Errorf("%s 更新响应无效，已停止", i.Name)
	}
	i.Version = u.Current
	i.Update = &u
	i.Status = "current"
	if u.Available {
		i.Status = "update_available"
	}
	return nil
}

func (i *Installation) Upgrade(ctx context.Context, log io.Writer) error {
	if i.Update == nil || !i.Update.Available || i.Channel != "native" || !slices.Contains(Native, i.Name) {
		return fmt.Errorf("没有已核对的原生更新")
	}
	if len(i.Shadowed) > 0 {
		return fmt.Errorf("%s 存在多个安装路径，先用 siti tools which 检查", i.Name)
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, i.Path, "update")
	cmd.Env = append(os.Environ(), "SITI_EVAL_FILE=")
	cmd.Stdout = log
	cmd.Stderr = log
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s update: %w", i.Name, err)
	}
	if err := i.ReadVersion(ctx); err != nil {
		return fmt.Errorf("更新后读取版本: %w", err)
	}
	if i.Version != i.Update.Latest {
		return fmt.Errorf("%s 更新后版本 %s 与计划 %s 不符", i.Name, i.Version, i.Update.Latest)
	}
	return nil
}
