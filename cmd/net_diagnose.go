package cmd

import (
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"sync"

	"github.com/SeSiTing/siti-cli/internal/diagnose"
	"github.com/spf13/cobra"
)

func diagnoseHost(c *cobra.Command, target *url.URL) []diagnose.Route {
	result := []diagnose.Route{diagnose.Probe(c.Context(), target, "direct", nil)}
	via := func(name string, proxy *url.URL, err error) {
		if err != nil {
			result = append(result, diagnose.Route{Target: target.Host, Via: name, Stage: "proxy_config", Status: "failed"})
		} else if proxy != nil {
			r := diagnose.Probe(c.Context(), target, name, proxy)
			if result[0].Status == "ok" && r.Status == "failed" {
				r.Suggestion = "检查终端代理和 NO_PROXY"
				if name == "git" {
					r.Suggestion = "检查对应 URL 的 Git 代理配置"
				}
			}
			result = append(result, r)
		}
	}
	proxy, err := http.ProxyFromEnvironment(&http.Request{URL: target})
	via("terminal", proxy, err)
	if _, err := exec.LookPath("git"); err == nil {
		out, e := exec.CommandContext(c.Context(), "git", "config", "--get-urlmatch", "http.proxy", target.String()).Output()
		if exit, ok := e.(*exec.ExitError); ok && exit.ExitCode() == 1 {
			return result
		}
		if value := strings.TrimSpace(string(out)); value != "" && e == nil {
			if !strings.Contains(value, "://") {
				value = "http://" + value
			}
			p, e := url.Parse(value)
			via("git", p, e)
		} else if e != nil {
			via("git", nil, e)
		}
	}
	return result
}

func diagnoseNetwork(c *cobra.Command, args []string) error {
	preset, _ := c.Flags().GetString("preset")
	if len(args) > 0 && preset != "" {
		return fmt.Errorf("不能同时指定域名和 --preset")
	}
	targets := args
	if len(targets) == 0 {
		switch preset {
		case "":
			targets = []string{"github.com"}
		case "brew":
			targets = []string{"github.com", "formulae.brew.sh", "ghcr.io"}
		case "ai":
			targets = []string{"api.anthropic.com", "api.openai.com"}
		default:
			return fmt.Errorf("未知的预设 %q", preset)
		}
	}
	groups := make([][]diagnose.Route, len(targets))
	var wg sync.WaitGroup
	for i, name := range targets {
		u, err := url.Parse("https://" + name)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Host != name || strings.ContainsAny(name, "/?#@") {
			return fmt.Errorf("请使用域名或 host:port")
		}
		wg.Add(1)
		go func() { defer wg.Done(); groups[i] = diagnoseHost(c, u) }()
	}
	wg.Wait()
	var rows []diagnose.Route
	failed := 0
	for _, group := range groups {
		for _, r := range group {
			rows = append(rows, r)
			if r.Status == "failed" {
				failed++
			}
			if !wantsJSON(c) {
				fmt.Fprintf(c.OutOrStdout(), "%s  %-9s %-8s %dms", r.Target, r.Via, r.Status, r.Duration)
				for _, key := range []string{"dns", "tcp", "tls", "http"} {
					if ms, ok := r.Timings[key]; ok {
						fmt.Fprintf(c.OutOrStdout(), "  %s=%dms", key, ms)
					}
				}
				if r.HTTP != 0 {
					fmt.Fprintf(c.OutOrStdout(), "  HTTP %d", r.HTTP)
				} else {
					fmt.Fprintf(c.OutOrStdout(), "  失败阶段 %s", r.Stage)
				}
				if r.Suggestion != "" {
					fmt.Fprintf(c.OutOrStdout(), "  → %s", r.Suggestion)
				}
				fmt.Fprintln(c.OutOrStdout())
			}
		}
	}
	if wantsJSON(c) {
		if err := writeJSON(c, rows); err != nil {
			return err
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d 条网络路径检查失败", failed)
	}
	return nil
}

func init() {
	c := &cobra.Command{Use: "diagnose [host]", Short: "按 DNS、TCP、TLS、HTTPS 阶段比较直连和已配置代理", Args: cobra.MaximumNArgs(1), RunE: diagnoseNetwork}
	c.Flags().String("preset", "", "检测一组域名：ai 或 brew")
	addJSON(c)
	netCmd.AddCommand(c)
}
