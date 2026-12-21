package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"time"

	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/SeSiTing/siti-cli/internal/network"
	"github.com/SeSiTing/siti-cli/internal/tools"
	"github.com/SeSiTing/siti-cli/internal/tunnel"
	"github.com/spf13/cobra"
)

type check struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	Value      string `json:"value,omitempty"`
	Suggestion string `json:"suggestion,omitempty"`
}

type report struct {
	Schema      string              `json:"schema_version"`
	Tool        string              `json:"tool"`
	Version     string              `json:"version"`
	Status      string              `json:"status"`
	Checks      []check             `json:"checks"`
	Offline     *bool               `json:"offline,omitempty"`
	GitHub      *tools.GitHubStatus `json:"github,omitempty"`
	CapturedAt  string              `json:"captured_at,omitempty"`
	Differences []string            `json:"differences,omitempty"`
}

func (r *report) add(id, status, value, hint string) {
	r.Checks = append(r.Checks, check{id, status, value, hint})
	if status == "failed" || status == "warning" && r.Status == "ok" {
		r.Status = status
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func proxySnapshot() (map[string]any, error) {
	entries, err := globalGitProxies()
	if err != nil {
		return nil, err
	}
	managed, scoped := false, false
	for _, e := range entries {
		if isManagedGitProxyKey(e.key) {
			managed = true
		} else {
			scoped = true
		}
	}
	var system map[string]string
	if runtime.GOOS == "darwin" {
		system, _ = macOSSystemProxies()
	}
	clash := detectClashRuntime(system, system != nil)
	return map[string]any{"terminal": terminalProxyActive(), "git": managed, "git_scoped": scoped, "system": system, "clash": map[string]any{"core": clash.coreRunning, "process_known": clash.processKnown, "tun": clash.tunActive, "port_open": clash.portOpen}}, nil
}

func (r *report) networkChecks() {
	dir, err := network.DefaultConfigDir()
	if err != nil {
		r.add("network", "failed", "home", "")
		return
	}
	state, ok, err := network.ReadActive(dir)
	if err != nil {
		r.add("network.profile", "failed", "invalid", "siti config check")
	} else if !ok {
		r.add("network.profile", "ok", "unmanaged", "")
	} else {
		m, e := network.NewManager()
		if e == nil {
			var status network.StatusResult
			status, e = m.Status()
			if e == nil && !status.InSync() {
				e = fmt.Errorf("网络状态偏离配置")
			}
		}
		if e != nil {
			r.add("network.profile", "failed", "unavailable", "siti net status")
		} else {
			r.add("network.profile", "ok", state.Profile, "")
		}
	}
	p, err := proxySnapshot()
	if err != nil {
		r.add("proxy", "failed", "git_config", "siti proxy status")
		return
	}
	r.add("proxy.terminal", "ok", onOff(p["terminal"].(bool)), "")
	r.add("proxy.git", "ok", onOff(p["git"].(bool)), "")
	clash := p["clash"].(map[string]any)
	r.add("proxy.tun", "ok", onOff(clash["tun"].(bool)), "")
	if err := preflightUpgradeProxy(); err != nil {
		r.add("proxy.local", "failed", "unreachable", "siti proxy status")
	}
}

func (r *report) aiChecks(ctx context.Context) {
	pp, err := availableProviders()
	if err != nil {
		r.add("ai.providers", "failed", "unavailable", "siti ai list")
		return
	}
	name := config.CurrentProvider(pp)
	if os.Getenv("ANTHROPIC_BASE_URL") != "" && name == "" {
		name = "custom"
	}
	if name != "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") == "" && os.Getenv("ANTHROPIC_API_KEY") == "" {
		r.add("ai.claude", "warning", "missing_key", "siti ai health")
	} else {
		r.add("ai.claude", "ok", firstNonEmpty(name, "unmanaged"), "")
	}
	grok := "unmanaged"
	for _, p := range pp {
		if config.GrokModelID(p) == os.Getenv("SITI_GROK_MODEL_ID") {
			grok = p.DisplayName()
		}
	}
	r.add("ai.grok", "ok", grok, "")
	status, err := config.ReadCodexStatus()
	if err != nil {
		r.add("ai.codex", "failed", "invalid_config", "siti ai current")
	} else {
		r.add("ai.codex", "ok", firstNonEmpty(status.ProviderName, "unmanaged"), "")
	}
	buf, _ := ctx.Value(evalKey{}).(*evalBuffer)
	if buf == nil || buf.path == "" {
		r.add("shell.wrapper", "warning", "off", "siti init "+detectShell())
	} else {
		r.add("shell.wrapper", "ok", "on", "")
	}
}

func (r *report) toolChecks(ctx context.Context, versions bool) {
	for _, name := range tools.Known {
		i := tools.Detect(name)
		value := i.Channel
		if name != "siti" && i.Path == "" {
			r.add("tools."+name, "skipped", "missing", "")
			continue
		}
		if name == "siti" {
			value = r.Version
		} else if versions && slices.Contains(tools.Native, name) && i.Path != "" {
			if err := i.ReadVersion(ctx); err != nil {
				r.add("tools."+name, "warning", "unknown_version", "siti tools which "+name)
				continue
			}
			value += " " + i.Version
		}
		if len(i.Shadowed) > 0 {
			r.add("tools."+name, "warning", value, "siti tools which "+name)
		} else {
			r.add("tools."+name, "ok", value, "")
		}
	}
}

func (r *report) integrations(ctx context.Context) {
	for _, name := range tools.Native {
		id := "integration." + name
		i := tools.Detect(name)
		if i.Channel != "native" {
			r.add(id, "warning", i.Channel, "siti tools which "+name)
			continue
		}
		bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
		out, err := exec.CommandContext(bounded, i.Path, "doctor").Output()
		cancel()
		var child struct {
			Tool, Status string
			Offline      bool
			Schema       string `json:"schema_version"`
		}
		if json.Unmarshal(out, &child) != nil || (err != nil && child.Status != "failed") || child.Tool != name || child.Schema != "1" || !child.Offline || !slices.Contains([]string{"ok", "warning", "failed"}, child.Status) {
			r.add(id, "warning", "unavailable", name+" --help")
			continue
		}
		r.add(id, child.Status, "offline", name+" doctor")
	}
}

func (r *report) tunnelChecks() {
	m, err := tunnel.NewManager()
	if err != nil {
		r.add("tunnel", "warning", "unavailable", "siti tunnel list")
		return
	}
	names, err := m.List()
	if err != nil {
		r.add("tunnel", "failed", "invalid", "siti config check")
		return
	}
	for _, name := range names {
		running, err := m.MasterRunning(name)
		if err != nil {
			r.add("tunnel."+name, "failed", "invalid", "siti config check")
			continue
		}
		r.add("tunnel."+name, "ok", onOff(running), "")
	}
}

func (r *report) compare(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var past report
	if json.Unmarshal(data, &past) != nil || past.Schema != r.Schema || past.Tool != r.Tool || len(past.Checks) == 0 {
		return fmt.Errorf("需要由 siti doctor --json 生成的报告")
	}
	if past.Offline == nil || !*past.Offline {
		return fmt.Errorf("需要离线 doctor 报告")
	}
	if past.Version != r.Version {
		r.Differences = append(r.Differences, "version")
	}
	old := map[string]check{}
	for _, item := range past.Checks {
		if _, duplicate := old[item.ID]; duplicate || item.ID == "" || !slices.Contains([]string{"ok", "warning", "failed", "skipped"}, item.Status) {
			return fmt.Errorf("对比报告包含无效的检查项")
		}
		old[item.ID] = item
	}
	for _, item := range r.Checks {
		if prev := old[item.ID]; prev.Value != item.Value || prev.Status != item.Status {
			r.Differences = append(r.Differences, item.ID)
		}
		delete(old, item.ID)
	}
	for id := range old {
		r.Differences = append(r.Differences, id)
	}
	slices.Sort(r.Differences)
	if len(r.Differences) > 0 && r.Status == "ok" {
		r.Status = "warning"
	}
	return nil
}

func (r report) render(c *cobra.Command) error {
	r.CapturedAt = time.Now().UTC().Format(time.RFC3339)
	if wantsJSON(c) {
		if err := writeJSON(c, r); err != nil {
			return err
		}
	} else {
		for _, item := range r.Checks {
			mark := map[string]string{"ok": "✓", "warning": "!", "failed": "✗", "skipped": "↷"}[item.Status]
			fmt.Fprintf(c.OutOrStdout(), "%s %-23s %s", mark, item.ID, item.Value)
			if item.Suggestion != "" && item.Status != "ok" {
				fmt.Fprintf(c.OutOrStdout(), "  → %s", item.Suggestion)
			}
			fmt.Fprintln(c.OutOrStdout())
		}
		for _, id := range r.Differences {
			fmt.Fprintf(c.OutOrStdout(), "! 差异 %q\n", id)
		}
	}
	if r.Status == "failed" || r.Status == "warning" && flagOn(c, "strict") {
		return fmt.Errorf("检查未通过，请查看诊断结果")
	}
	return nil
}

func doctor(c *cobra.Command, _ []string) error {
	github := flagOn(c, "github")
	r := report{Schema: "1", Tool: "siti", Version: c.Root().Version, Status: "ok", Offline: new(!github)}
	all := !github && !flagOn(c, "network") && !flagOn(c, "ai") && !flagOn(c, "tools") && !flagOn(c, "tunnel") && !flagOn(c, "path")
	if all {
		r.add("system", "ok", runtime.GOOS+"/"+runtime.GOARCH, "")
	}
	// Check PATH before any helpers (git, ssh, version probes or integrations) can run.
	showPath := all || flagOn(c, "tools") || flagOn(c, "path")
	safePath := true
	if showPath || github || flagOn(c, "network") || flagOn(c, "tunnel") || flagOn(c, "integrations") {
		safePath = r.pathChecks(showPath, flagOn(c, "path"))
	}
	if showPath && c.Name() == "doctor" {
		r.linkChecks(flagOn(c, "path"))
	}
	if all || flagOn(c, "network") {
		if safePath {
			r.networkChecks()
		} else {
			r.add("network", "skipped", "unsafe_path", "siti doctor --path")
		}
	}
	if all || flagOn(c, "ai") {
		r.aiChecks(c.Context())
	}
	if all || flagOn(c, "tools") {
		r.toolChecks(c.Context(), safePath && c.Name() == "doctor")
	}
	if github {
		if safePath {
			r.githubChecks(tools.CheckGitHub(c.Context()))
		} else {
			r.add("github.auth", "skipped", "unsafe_path", "siti doctor --path")
			r.add("github.rate_limit", "skipped", "unsafe_path", "siti doctor --path")
		}
	} else if (all || flagOn(c, "tools")) && c.Name() == "doctor" {
		r.add("github", "skipped", "offline", "用 siti doctor --github 检查 gh 登录态和 API 额度")
	}
	if all || flagOn(c, "tunnel") {
		if safePath {
			r.tunnelChecks()
		} else {
			r.add("tunnel", "skipped", "unsafe_path", "siti doctor --path")
		}
	}
	if flagOn(c, "integrations") {
		if safePath {
			r.integrations(c.Context())
		} else {
			for _, name := range tools.Native {
				r.add("integration."+name, "skipped", "unsafe_path", "siti doctor --path")
			}
		}
	}
	if path, _ := c.Flags().GetString("compare"); path != "" {
		if err := r.compare(path); err != nil {
			return err
		}
	}
	return r.render(c)
}

func init() {
	d := &cobra.Command{Use: "doctor", Short: "默认离线诊断本机环境和 PATH，可选联网检查 GitHub", RunE: doctor}
	d.Flags().Bool("path", false, "检查 PATH 目录及上级的写权限和目录内失效软链接")
	for _, name := range []string{"network", "ai", "tools", "tunnel"} {
		d.Flags().Bool(name, false, "检查 "+name)
	}
	d.Flags().Bool("github", false, "联网检查 gh 在 github.com 的登录态和 GitHub REST API 剩余额度")
	d.Flags().Bool("integrations", false, "调用已安装的 bl-ops 和 coder-cli 的离线 doctor")
	d.Flags().String("compare", "", "与同参数的离线 doctor JSON 报告比较")
	d.MarkFlagsMutuallyExclusive("github", "compare")
	d.Args = cobra.MatchAll(cobra.NoArgs, func(c *cobra.Command, _ []string) error { return c.ValidateFlagGroups() })
	d.Flags().Bool("strict", false, "有警告或差异时也返回失败")
	status := &cobra.Command{Use: "status", Short: "汇总本机环境状态", Args: cobra.NoArgs, RunE: doctor}
	line := &cobra.Command{Use: "statusline", Short: "输出单行 Claude 和代理状态", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		pp, err := config.ReadProviders()
		if err != nil {
			return err
		}
		fmt.Fprintf(c.OutOrStdout(), "claude=%s proxy=%s\n", firstNonEmpty(config.CurrentProvider(pp), "unmanaged"), onOff(terminalProxyActive()))
		return nil
	}}
	addJSON(d, status, proxyStatusCmd)
	rootCmd.AddCommand(d, status, line)
}
