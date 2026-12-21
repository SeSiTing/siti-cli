package cmd

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/SeSiTing/siti-cli/internal/ai"
	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/SeSiTing/siti-cli/internal/network"
	"github.com/SeSiTing/siti-cli/internal/profile"
	"github.com/SeSiTing/siti-cli/internal/tunnel"
	"github.com/spf13/cobra"
)

type configSource struct {
	kind     string
	dir      func() (string, error)
	list     func(string) ([]string, error)
	validate func(string, string) error
}

var sources = []configSource{
	{"net", network.DefaultConfigDir, network.ListProfiles, func(d, n string) error { _, err := network.ReadProfile(d, n); return err }},
	{"tunnel", tunnel.DefaultConfigDir, tunnel.ListProfiles, func(d, n string) error { _, err := tunnel.ReadProfile(d, n); return err }},
	{"profile", profile.DefaultConfigDir, profile.ListProfiles, func(d, n string) error {
		p, err := profile.ReadProfile(d, n)
		if err != nil {
			return err
		}
		return p.ValidateReferences()
	}},
}

func configCheck(c *cobra.Command, _ []string) error {
	r := report{Schema: "1", Tool: "siti", Version: c.Root().Version, Status: "ok"}
	for _, source := range sources {
		dir, err := source.dir()
		if err != nil {
			return err
		}
		names, err := source.list(dir)
		if err != nil {
			r.add(source.kind, "failed", "unreadable", "")
			continue
		}
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			n := entry.Name()
			if strings.HasSuffix(n, ".yml") || strings.HasSuffix(n, ".yaml") && !profile.ValidName(strings.TrimSuffix(n, ".yaml")) {
				r.add(source.kind+".filename", "warning", "ignored_yaml", "使用合法名称与 .yaml 后缀")
			}
		}
		for _, name := range names {
			id := source.kind + "." + name
			if err := source.validate(dir, name); err != nil {
				r.add(id, "failed", "invalid", "siti config edit "+source.kind+" "+name)
				continue
			}
			r.add(id, "ok", "valid", "")
		}
		if source.kind == "net" {
			if _, _, err := network.ReadActive(dir); err != nil {
				r.add("net.active", "failed", "invalid", "siti net status")
			}
		}
	}
	pp, err := config.ReadProviders()
	if err != nil {
		return err
	}
	for _, p := range pp {
		if p.IsSkipped(config.ReadSkipList()) {
			continue
		}
		for _, base := range []string{p.BaseURL(), p.GrokBaseURL(), p.CodexBaseURL()} {
			if base == "" {
				continue
			}
			if _, err := ai.Endpoint(base); err != nil {
				r.add("ai."+p.DisplayName(), "failed", "invalid_endpoint", "siti ai list")
				break
			}
		}
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") != "" {
		r.add("ai.claude.auth", "warning", "conflicting_keys", "核对 ANTHROPIC_API_KEY 和 ANTHROPIC_AUTH_TOKEN")
	}
	for _, k := range []string{"http_proxy", "https_proxy", "all_proxy", "no_proxy"} {
		v, alt := os.Getenv(k), os.Getenv(strings.ToUpper(k))
		if v != "" && alt != "" && v != alt {
			r.add("proxy."+k, "warning", "conflicting_case", "siti proxy status")
		}
	}
	if _, err := config.ReadCodexStatus(); err != nil {
		r.add("ai.codex", "failed", "invalid_config", "siti ai current")
	}
	return r.render(c)
}

func editConfig(c *cobra.Command, args []string) error {
	for _, source := range sources {
		if source.kind == args[0] {
			return editFile(c, source, args[1])
		}
	}
	return fmt.Errorf("配置类型应为 net、tunnel 或 profile")
}

func editFile(c *cobra.Command, s configSource, name string) error {
	if !profile.ValidName(name) {
		return fmt.Errorf("配置名称无效")
	}
	editor := strings.Fields(firstNonEmpty(os.Getenv("VISUAL"), os.Getenv("EDITOR")))
	if len(editor) == 0 {
		return fmt.Errorf("请先设置 VISUAL 或 EDITOR")
	}
	path, err := exec.LookPath(editor[0])
	if err != nil {
		return err
	}
	d, err := s.dir()
	if err != nil {
		return err
	}
	dst := filepath.Join(d, name+".yaml")
	read := func(path string) ([]byte, bool, error) {
		stat, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		if !stat.Mode().IsRegular() {
			return nil, false, fmt.Errorf("只支持普通 YAML 文件")
		}
		b, err := os.ReadFile(path)
		return b, true, err
	}
	original, exists, err := read(dst)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(d, 0700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(d, ".edit-*")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, name+".yaml")
	defer os.Remove(dir)
	if err = os.WriteFile(tmp, original, 0600); err != nil {
		return err
	}
	cmd := exec.CommandContext(c.Context(), path, append(editor[1:], tmp)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = c.InOrStdin(), c.OutOrStdout(), c.ErrOrStderr()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("编辑未完成，原配置未修改，草稿 %s: %w", tmp, err)
	}
	updated, ok, err := read(tmp)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	if bytes.Equal(updated, original) {
		return os.Remove(tmp)
	}
	if err := s.validate(dir, name); err != nil {
		return fmt.Errorf("配置校验失败，原配置未修改，草稿保留在 %s", tmp)
	}
	current, stillExists, err := read(dst)
	if err != nil || exists != stillExists || !bytes.Equal(original, current) {
		return fmt.Errorf("原配置已改变，草稿保留在 %s", tmp)
	}
	if err = os.Chmod(tmp, 0600); err != nil {
		return err
	}
	if err = os.Rename(tmp, dst); err != nil {
		return err
	}
	fmt.Fprintln(c.OutOrStdout(), dst)
	return nil
}

func init() {
	parent := &cobra.Command{Use: "config", Short: "校验与编辑个人配置"}
	check := &cobra.Command{Use: "check", Short: "离线校验 YAML、场景引用与环境变量冲突", Args: cobra.NoArgs, RunE: configCheck}
	check.Flags().Bool("strict", false, "警告也视为失败")
	addJSON(check)
	edit := &cobra.Command{Use: "edit <net|tunnel|profile> <name>", Short: "用 VISUAL 或 EDITOR 编辑 YAML 草稿，通过校验后替换", Args: cobra.ExactArgs(2), RunE: editConfig}
	parent.AddCommand(check, edit)
	rootCmd.AddCommand(parent)
}
