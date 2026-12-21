package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/SeSiTing/siti-cli/internal/ai"
	"github.com/SeSiTing/siti-cli/internal/config"
	"github.com/SeSiTing/siti-cli/internal/profile"
	"github.com/spf13/cobra"
)

func processEnv(env []string, overrides map[string]string) []string {
	result := make([]string, 0, len(env)+len(overrides))
	for _, s := range env {
		k, _, _ := strings.Cut(s, "=")
		if _, ok := overrides[k]; !ok {
			result = append(result, s)
		}
	}
	for k, v := range overrides {
		if v != "" {
			result = append(result, k+"="+v)
		}
	}
	return result
}

// A second Codex provider override could route the temporary token to a
// different endpoint. Other per-invocation preferences are still allowed.
func conflictingCodexConfig(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		var override string
		switch {
		case arg == "--oss", arg == "--local-provider", strings.HasPrefix(arg, "--local-provider="):
			return true
		case arg == "-c" || arg == "--config":
			i++
			if i >= len(args) {
				return true
			}
			override = args[i]
		case strings.HasPrefix(arg, "--config="):
			override = strings.TrimPrefix(arg, "--config=")
		case strings.HasPrefix(arg, "-c"):
			override = strings.TrimPrefix(strings.TrimPrefix(arg, "-c"), "=")
		default:
			continue
		}
		key, _, _ := strings.Cut(override, "=")
		key = strings.Trim(strings.TrimSpace(key), "'\"")
		if key == "model_provider" || key == "model_providers" || strings.HasPrefix(key, "model_providers.") {
			return true
		}
	}
	return false
}

func runAI(name string, args []string, env map[string]string) ([]string, error) {
	providers, err := availableProviders()
	if err != nil {
		return nil, err
	}
	p, ok := providers.Find(name)
	if !ok {
		return nil, fmt.Errorf("找不到可用服务商 %q", name)
	}
	switch filepath.Base(args[0]) {
	case "codex":
		if conflictingCodexConfig(args[1:]) {
			return nil, fmt.Errorf("--ai 与显式的 Codex 服务商覆盖冲突")
		}
		if !p.SupportsCodex() {
			return nil, fmt.Errorf("该服务商未配置 Responses API")
		}
		if _, e := ai.Endpoint(p.CodexBaseURL()); e != nil {
			return nil, e
		}
		key := os.Getenv(p.CodexAuthTokenVar)
		if key == "" {
			key, err = config.GetCredential(p.DisplayName())
			if err != nil || key == "" {
				return nil, fmt.Errorf("缺少 %s 的 Codex 凭证", p.DisplayName())
			}
		}
		env["SITI_RUN_API_KEY"] = key
		options := []string{"-c", `model_provider="siti-run"`, "-c", `model_providers.siti-run.name="siti-run"`, "-c", "model_providers.siti-run.base_url=" + strconv.Quote(p.CodexBaseURL()), "-c", `model_providers.siti-run.wire_api="responses"`, "-c", `model_providers.siti-run.env_key="SITI_RUN_API_KEY"`, "-c", "model=" + strconv.Quote(p.CodexModel())}
		return append(append([]string{args[0]}, options...), args[1:]...), nil
	case "grok":
		if !p.SupportsGrok() {
			return nil, fmt.Errorf("该服务商未配置 Chat Completions")
		}
		if _, e := ai.Endpoint(p.GrokBaseURL()); e != nil {
			return nil, e
		}
		if err := requireEnvKey(p.GrokAuthTokenVar); err != nil {
			return nil, err
		}
		if !config.GrokProviderReady(p) {
			return nil, fmt.Errorf("Grok 模型入口缺失或过期，请先运行 siti ai setup grok")
		}
		for _, arg := range args[1:] {
			if arg == "-m" || arg == "--model" || strings.HasPrefix(arg, "--model=") {
				return nil, fmt.Errorf("--ai 与显式 Grok 模型冲突")
			}
		}
		return append([]string{args[0], "--model", config.GrokModelID(p)}, args[1:]...), nil
	default:
		if _, e := ai.Endpoint(p.BaseURL()); e != nil {
			return nil, e
		}
		if err := requireEnvKey(p.AuthTokenVar); err != nil {
			return nil, err
		}
		env["ANTHROPIC_API_KEY"] = ""
		env["ANTHROPIC_AUTH_TOKEN"] = os.Getenv(p.AuthTokenVar)
		env["ANTHROPIC_BASE_URL"] = p.BaseURL()
		for _, k := range anthropicModelKeys {
			env[k] = p.Model()
		}
	}
	return args, nil
}

func isolatedRun(c *cobra.Command, args []string) error {
	if c.ArgsLenAtDash() != 0 {
		return fmt.Errorf("用法: siti run [选项] -- 命令 [参数...]")
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		return err
	}
	env := map[string]string{"SITI_EVAL_FILE": "", "SITI_WRAPPER": "", "SITI_SHELL": "", "SITI_RUN_API_KEY": ""}
	proxy, _ := c.Flags().GetString("proxy")
	provider, _ := c.Flags().GetString("ai")
	if scene, _ := c.Flags().GetString("profile"); scene != "" {
		d, err := profile.DefaultConfigDir()
		if err != nil {
			return err
		}
		p, err := profile.ReadProfile(d, scene)
		if err != nil {
			return err
		}
		if p.Persistent() {
			printErr("! run 仅采用终端代理和对应客户端的 AI 设置，忽略系统网络、Git 全局代理与隧道")
		}
		if proxy == "" {
			proxy = p.Proxy.Terminal
		}
		if provider == "" {
			switch filepath.Base(args[0]) {
			case "codex":
				provider = p.AI.Codex
			case "grok":
				provider = p.AI.Grok
			default:
				provider = p.AI.Claude
			}
		}
		if provider == "" && proxy == "" {
			return fmt.Errorf("该场景没有适用于当前命令的单进程设置")
		}
		env["SITI_RUN_PROFILE"] = scene
	}
	if proxy != "" {
		if proxy != "on" && proxy != "off" {
			return fmt.Errorf("--proxy 必须为 on 或 off")
		}
		for _, name := range []string{"http_proxy", "https_proxy", "all_proxy"} {
			v := ""
			if proxy == "on" {
				scheme := "http"
				if name == "all_proxy" {
					scheme = "socks5"
				}
				v = scheme + "://" + proxyHost + ":" + proxyPort
			}
			env[name], env[strings.ToUpper(name)] = v, v
		}
	}
	if provider != "" {
		args, err = runAI(provider, args, env)
		if err != nil {
			return err
		}
	}
	return syscall.Exec(path, args, processEnv(os.Environ(), env))
}

func init() {
	c := &cobra.Command{Use: "run [flags] -- command [args...]", Short: "仅为子命令选择 AI 和终端代理，保留其退出状态", Args: cobra.MinimumNArgs(1), RunE: isolatedRun}
	c.Flags().String("profile", "", "仅读取场景的终端代理和对应 AI 客户端，显式参数优先")
	c.Flags().String("ai", "", "服务商，按可执行文件名匹配 codex、grok，其他使用 Claude 环境变量")
	c.Flags().String("proxy", "", "终端代理 on/off，不修改 Git 持久配置")
	rootCmd.AddCommand(c)
}
