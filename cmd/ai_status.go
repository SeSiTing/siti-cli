package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/spf13/cobra"
)

var aiListCmd = &cobra.Command{
	Use:   "list",
	Short: "列出所有可用的 AI 服务商",
	Args:  cobra.NoArgs,
	RunE: func(c *cobra.Command, args []string) error {
		providers, err := config.ReadProviders()
		if err != nil {
			return fmt.Errorf("读取配置失败: %w", err)
		}
		skip := config.ReadSkipList()
		current := config.CurrentProvider(providers)
		if wantsJSON(c) {
			rows := []map[string]any{}
			for _, p := range providers {
				rows = append(rows, map[string]any{"provider": p.DisplayName(), "clients": strings.Split(clientSummary(p), ","), "skipped": p.IsSkipped(skip), "claude_key_set": os.Getenv(p.AuthTokenVar) != "", "current_claude": current == p.DisplayName()})
			}
			return writeJSON(c, rows)
		}
		fmt.Println("可用的 AI 服务商:")
		for _, p := range providers {
			marker := ""
			if p.DisplayName() == current {
				marker = " → 当前 Claude"
			}
			if p.IsSkipped(skip) {
				fmt.Printf("  ↷ %-15s [跳过]\n", p.DisplayName())
				continue
			}
			keyState := "缺少 " + p.AuthTokenVar
			if os.Getenv(p.AuthTokenVar) != "" {
				keyState = "key 已设置"
			}
			fmt.Printf("  • %-15s [%s] %s%s\n", p.DisplayName(), clientSummary(p), keyState, marker)
		}
		return nil
	},
}

var aiCurrentCmd = &cobra.Command{
	Use:   "current",
	Short: "显示各客户端当前 AI 配置",
	Args:  cobra.NoArgs,
	RunE: func(c *cobra.Command, args []string) error {
		clients, err := parseAIClients(aiCurrentClient, aiClients{claude: true, grok: true, codex: true})
		if err != nil {
			return err
		}
		providers, err := config.ReadProviders()
		if err != nil {
			return err
		}
		if wantsJSON(c) {
			data := map[string]any{}
			if clients.claude {
				data["claude"] = map[string]any{"scope": "shell", "provider": currentShellProvider(providers, "claude"), "model": os.Getenv("ANTHROPIC_MODEL")}
			}
			if clients.grok {
				name := currentShellProvider(providers, "grok")
				model := ""
				if p, ok := providers.Find(name); ok {
					model = p.GrokModel()
				}
				data["grok"] = map[string]any{"scope": "shell", "provider": name, "model": model}
			}
			if clients.codex {
				status, err := config.ReadCodexStatus()
				if err != nil {
					return err
				}
				data["codex"] = map[string]any{"scope": "global", "provider": firstNonEmpty(status.ProviderName, "unmanaged"), "model": status.Model}
			}
			return writeJSON(c, data)
		}
		if clients.claude {
			printShellCurrent("Claude", os.Getenv("ANTHROPIC_BASE_URL"), os.Getenv("ANTHROPIC_MODEL"), providers)
		}
		if clients.grok {
			printGrokCurrent(providers)
		}
		if clients.codex {
			status, err := config.ReadCodexStatus()
			if err != nil {
				return fmt.Errorf("读取 Codex 配置失败: %w", err)
			}
			if status.Managed {
				fmt.Printf("Codex   %-10s %-16s 全局（CLI/Desktop/IDE）\n", status.ProviderName, status.Model)
			} else {
				fmt.Println("Codex   未由 siti 管理")
			}
		}
		return nil
	},
}

var aiDoctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "检查 AI 切换配置与凭证",
	Args:  cobra.NoArgs,
	RunE: func(c *cobra.Command, args []string) error {
		providers, err := config.ReadProviders()
		if err != nil {
			return fmt.Errorf("读取配置失败: %w", err)
		}
		r := report{Schema: "1", Tool: "siti", Version: c.Root().Version, Status: "ok", Offline: new(true)}
		r.aiChecks(c.Context())
		for _, p := range providers {
			if p.IsSkipped(config.ReadSkipList()) {
				continue
			}
			id := "ai." + p.DisplayName()
			if os.Getenv(p.AuthTokenVar) == "" {
				r.add(id+".shell", "warning", "missing_key", p.AuthTokenVar)
			} else {
				r.add(id+".shell", "ok", "configured", "")
			}
			if p.SupportsCodex() {
				has, err := config.HasCredential(p.DisplayName())
				switch {
				case err != nil:
					r.add(id+".codex", "failed", "unavailable", "siti ai credential status")
				case has:
					r.add(id+".codex", "ok", "configured", "")
				default:
					r.add(id+".codex", "warning", "missing_credential", "siti ai credential import "+p.DisplayName()+" --from-env "+p.CodexAuthTokenVar)
				}
			}
		}
		if !config.GrokConfigReady() {
			r.add("ai.grok.model", "warning", "uninitialized", "siti ai setup grok")
		}
		return r.render(c)
	},
}

var aiTestCmd = &cobra.Command{
	Use: "test", Short: "匿名 HEAD 检查当前 Claude 端点，--live 才验证模型", Args: cobra.NoArgs, RunE: testCurrent,
}

var aiClearCmd = &cobra.Command{
	Use:   "clear",
	Short: "清除客户端切换配置",
	Args:  cobra.NoArgs,
	RunE: func(c *cobra.Command, args []string) error {
		clients, err := parseAIClients(aiClearClient, aiClients{claude: true, grok: true})
		if err != nil {
			return err
		}
		return selectClients(c, config.Provider{}, clients)
	},
}

func printShellCurrent(client, baseURL, model string, providers config.ProviderList) {
	if baseURL == "" {
		fmt.Printf("%-7s 未配置\n", client)
		return
	}
	provider := "custom"
	for _, p := range providers {
		candidate := p.BaseURL()
		if candidate == baseURL {
			provider = p.DisplayName()
			break
		}
	}
	if model == "" {
		model = "默认模型"
	}
	fmt.Printf("%-7s %-10s %-16s 当前 shell\n", client, provider, model)
}

func printGrokCurrent(providers config.ProviderList) {
	modelID := os.Getenv("SITI_GROK_MODEL_ID")
	if modelID == "" {
		fmt.Println("Grok    未由 siti 在当前 shell 管理")
		return
	}
	provider := "custom"
	model := modelID
	for _, p := range providers {
		if config.GrokModelID(p) == modelID {
			provider = p.DisplayName()
			model = p.GrokModel()
			break
		}
	}
	fmt.Printf("Grok    %-10s %-16s 当前 shell\n", provider, model)
}
