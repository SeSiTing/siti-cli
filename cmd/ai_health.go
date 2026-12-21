package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/SeSiTing/siti-cli/internal/ai"
	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/spf13/cobra"
)

func checkProvider(c *cobra.Command, p config.Provider, client, level string) ai.Result {
	var base, model, key string
	switch client {
	case "claude":
		base, model, key = p.BaseURL(), p.Model(), os.Getenv(p.AuthTokenVar)
	case "grok":
		if p.SupportsGrok() {
			base, model, key = p.GrokBaseURL(), p.GrokModel(), os.Getenv(p.GrokAuthTokenVar)
		}
	case "codex":
		if p.SupportsCodex() {
			base, model = p.CodexBaseURL(), p.CodexModel()
			if level != "network" {
				var err error
				key, err = config.GetCredential(p.DisplayName())
				if err != nil {
					return ai.Result{Provider: p.DisplayName(), Client: client, Level: level, Status: "failed", Reason: "credential_unavailable"}
				}
			}
		}
	}
	return ai.Probe(c.Context(), p.DisplayName(), client, level, base, model, key)
}

func showHealth(c *cobra.Command, rows []ai.Result) error {
	if wantsJSON(c) {
		if err := writeJSON(c, rows); err != nil {
			return err
		}
	}
	failed := 0
	for _, r := range rows {
		if r.Status == "failed" {
			failed++
		}
		if wantsJSON(c) {
			continue
		}
		fmt.Fprintf(c.OutOrStdout(), "%-14s %-8s %-8s %s %s", r.Provider, r.Client, r.Level, r.Status, r.Reason)
		if r.HTTP != 0 {
			fmt.Fprintf(c.OutOrStdout(), "  HTTP %d  %dms", r.HTTP, r.Latency)
		}
		fmt.Fprintln(c.OutOrStdout())
	}
	if failed > 0 {
		return fmt.Errorf("%d 项 AI 检查未通过", failed)
	}
	return nil
}

func testCurrent(c *cobra.Command, _ []string) error {
	level := "network"
	if flagOn(c, "live") {
		level = "live"
	}
	if level == "live" && os.Getenv("ANTHROPIC_AUTH_TOKEN") == "" {
		return fmt.Errorf("未设置 ANTHROPIC_AUTH_TOKEN")
	}
	r := ai.Probe(c.Context(), "current", "claude", level, os.Getenv("ANTHROPIC_BASE_URL"), os.Getenv("ANTHROPIC_MODEL"), os.Getenv("ANTHROPIC_AUTH_TOKEN"))
	return showHealth(c, []ai.Result{r})
}

func health(c *cobra.Command, _ []string) error {
	provider, _ := c.Flags().GetString("provider")
	client, _ := c.Flags().GetString("client")
	if client != "claude" && client != "grok" && client != "codex" && client != "all" {
		return fmt.Errorf("无效的客户端")
	}
	level := "local"
	if flagOn(c, "network") {
		level = "network"
	}
	if flagOn(c, "live") {
		if provider == "" || client == "all" {
			return fmt.Errorf("--live 需要 --provider 和单个客户端，可能产生推理费用")
		}
		level = "live"
	}
	pp, err := availableProviders()
	if err != nil {
		return err
	}
	var rows []ai.Result
	for _, p := range pp {
		if provider != "" && !strings.EqualFold(p.Name, provider) {
			continue
		}
		for _, name := range []string{"claude", "grok", "codex"} {
			if client != "all" && client != name {
				continue
			}
			r := checkProvider(c, p, name, level)
			if r.Reason == "unsupported" && client == "all" {
				r.Status = "skipped"
			}
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return fmt.Errorf("服务商不存在或被跳过")
	}
	return showHealth(c, rows)
}

func recommend(c *cobra.Command, pp config.ProviderList, client string) (config.Provider, error) {
	for _, name := range []string{os.Getenv("SITI_AI_PREFER"), ""} {
		for _, p := range pp {
			if name != "" && !strings.EqualFold(p.Name, name) {
				continue
			}
			clients, err := parseAIClients(client, aiClients{claude: true, grok: p.SupportsGrok()})
			if err != nil {
				return config.Provider{}, err
			}
			if clients.claude && checkProvider(c, p, "claude", "local").Status != "ok" || clients.grok && checkProvider(c, p, "grok", "local").Status != "ok" || clients.codex && checkProvider(c, p, "codex", "local").Status != "ok" {
				continue
			}
			return p, nil
		}
		if name == "" {
			break
		}
	}
	return config.Provider{}, fmt.Errorf("没有满足本地配置和凭证要求的服务商")
}

func init() {
	h := &cobra.Command{Use: "health", Short: "检查 AI 配置，按需检测网络或协议", Args: cobra.NoArgs, RunE: health}
	h.Flags().String("provider", "", "限制为一个服务商")
	h.Flags().String("client", "claude", "claude、grok、codex 或 all")
	h.Flags().Bool("network", false, "匿名 HEAD 检查，不验证密钥和模型")
	h.Flags().Bool("live", false, "使用所选服务商凭证发送一条最小推理请求，可能收费")
	h.MarkFlagsMutuallyExclusive("live", "network")
	aiTestCmd.Flags().Bool("live", false, "使用当前 Claude 配置进行一次真实推理，可能收费")
	aiSwitchCmd.Flags().Bool("best", false, "按 SITI_AI_PREFER 及本地可用配置自动选择")
	rec := &cobra.Command{Use: "recommend", Short: "按客户端、凭证和 SITI_AI_PREFER 推荐本地可用配置", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		pp, err := availableProviders()
		if err != nil {
			return err
		}
		client, _ := c.Flags().GetString("client")
		p, err := recommend(c, pp, client)
		if err != nil {
			return err
		}
		if wantsJSON(c) {
			return writeJSON(c, map[string]string{"provider": p.DisplayName(), "basis": "local"})
		}
		fmt.Fprintln(c.OutOrStdout(), p.DisplayName())
		return nil
	}}
	rec.Flags().String("client", "default", "default、claude、grok、codex 或 all")
	addJSON(h, rec, aiTestCmd)
	aiCmd.AddCommand(h, rec)
}
