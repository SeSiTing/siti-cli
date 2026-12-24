package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/x/term"
	"github.com/spf13/cobra"
)

type browserRequest struct {
	Action  string     `json:"action"`
	Target  string     `json:"target"`
	Product string     `json:"product,omitempty"`
	Tenant  string     `json:"tenant,omitempty"`
	Plan    *loginPlan `json:"plan,omitempty"`
}

func handoff(c *cobra.Command, r browserRequest) error {
	if wantsJSON(c) {
		return writeJSON(c, r)
	}
	if !term.IsTerminal(os.Stdin.Fd()) {
		return errors.New("非交互环境请使用 --json 将请求交给当前 siti-login Skill")
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	prompt := "使用 $siti-login 的 browser.mjs 执行以下本机浏览器请求。不要递归启动 Codex，不输出凭据，不覆盖身份，生产登录先审核。若无浏览器连接请报告限制。" + string(raw)
	proc := exec.CommandContext(c.Context(), "codex", prompt)
	proc.Stdin = os.Stdin
	proc.Stdout = c.OutOrStdout()
	proc.Stderr = c.ErrOrStderr()
	return proc.Run()
}

func pickTarget(home, product, q, env, role string, interactive bool) (factoryHit, error) {
	rows, err := authIndex(home, product)
	if err != nil {
		return factoryHit{}, err
	}
	var hits []factoryHit
	if q == "" {
		for _, r := range rows {
			if r.Status == "candidate" && (env == "" || r.Env == env) {
				hits = append(hits, factoryHit{r.authScope, r.factory, r.Review})
			}
		}
	} else {
		hits = searchFactories(rows, q, env)
	}
	hits = slices.DeleteFunc(hits, func(h factoryHit) bool { return role != "" && !strings.EqualFold(role, h.Role) })
	if len(hits) == 0 {
		return factoryHit{}, errors.New("没有匹配的已核验工厂")
	}
	if !interactive {
		if len(hits) != 1 || q == "" {
			return factoryHit{}, errors.New("请用 auth search 查看候选，并指定完整工厂号、--env 和 --role")
		}
		return hits[0], nil
	}
	path := filepath.Join(home, ".siti", "auth", "recent-"+product+".json")
	var recent authScope
	if data, e := os.ReadFile(path); e == nil {
		_ = json.Unmarshal(data, &recent)
	}
	var selected int
	var opts []huh.Option[int]
	for i, h := range hits {
		label := fmt.Sprintf("%s %s %q %s", h.Env, h.Tenant, h.Factory, h.Role)
		if h.Review {
			label += " [生产需审批]"
		}
		if h.authScope == recent {
			selected = i
			opts = append([]huh.Option[int]{huh.NewOption("最近选择 "+label, i)}, opts...)
		} else {
			opts = append(opts, huh.NewOption(label, i))
		}
	}
	i := selected
	if len(hits) > 1 || q == "" {
		if err := huh.NewSelect[int]().Title("选择工厂与角色（/ 搜索）").Value(&i).Options(opts...).Run(); err != nil {
			return factoryHit{}, err
		}
	}
	if os.MkdirAll(filepath.Dir(path), 0700) == nil {
		if f, e := os.CreateTemp(filepath.Dir(path), ".selection-*"); e == nil {
			defer os.Remove(f.Name())
			e = json.NewEncoder(f).Encode(hits[i].authScope)
			if f.Close() == nil && e == nil {
				_ = os.Rename(f.Name(), path)
			}
		}
	}
	return hits[i], nil
}

func sessionCmd(action string) *cobra.Command {
	var env, role, product, profile, browser string
	c := &cobra.Command{Use: "status", Short: "通过 siti-login 检查当前浏览器的黑湖会话", Args: cobra.NoArgs}
	if action == "login" {
		c.Use = "login [工厂号前缀或名称]"
		c.Short = "选厂并交给 siti-login 复用会话或登录"
		c.Args = cobra.MaximumNArgs(1)
		c.Flags().StringVar(&env, "env", "", "登录环境")
		c.Flags().StringVar(&role, "role", "", "角色别名")
		c.Flags().StringVar(&product, "product", "v3", "v3、agent、code 或 usage")
	}
	c.Flags().StringVar(&profile, "profile", "", "Chrome 资料 999、666、9909")
	c.Flags().StringVar(&browser, "browser", "iab", "iab 或 chrome")
	addJSON(c)
	c.RunE = func(c *cobra.Command, args []string) error {
		if c.Flags().Changed("profile") && profile == "" {
			return errors.New("请指定 Chrome 资料")
		}
		if profile != "" && !c.Flags().Changed("browser") {
			browser = "chrome"
		}
		target := browser
		switch browser {
		case "iab":
			if profile != "" {
				return errors.New("内置浏览器不能指定 Chrome 资料")
			}
		case "chrome":
			if profile == "" {
				profile = "999"
			}
			if !slices.Contains([]string{"999", "666", "9909"}, profile) {
				return errors.New("未知 Chrome 资料")
			}
			target = profile
		default:
			return errors.New("浏览器需为 iab 或 chrome")
		}
		req := browserRequest{Action: action, Target: target}
		if action == "login" {
			home, e := os.UserHomeDir()
			if e != nil {
				return e
			}
			q := strings.TrimSpace(strings.Join(args, ""))
			hit, e := pickTarget(home, product, q, env, role, !wantsJSON(c) && term.IsTerminal(os.Stdin.Fd()))
			if e != nil {
				return e
			}
			p, e := planLogin(home, browser, []string{product, hit.Env, hit.Tenant}, hit.Role)
			if e != nil {
				return e
			}
			p.Profile = profile
			req.Plan = &p
			req.Tenant = hit.Tenant
			req.Product = product
		}
		return handoff(c, req)
	}
	return c
}

func chromeInstall(home string) map[string]string {
	result := map[string]string{"999": "unknown", "666": "unknown", "9909": "unknown"}
	if runtime.GOOS != "darwin" {
		return result
	}
	root := filepath.Join(home, "Library/Application Support/Google/Chrome")
	var state struct {
		Profile struct {
			Info map[string]struct{ Name string } `json:"info_cache"`
		}
	}
	raw, e := os.ReadFile(filepath.Join(root, "Local State"))
	if e != nil || json.Unmarshal(raw, &state) != nil {
		return result
	}
	for dir, v := range state.Profile.Info {
		k, ok := strings.CutPrefix(v.Name, "Siting")
		if !ok || !filepath.IsLocal(dir) || filepath.Base(dir) != dir {
			continue
		}
		if _, ok := result[k]; !ok {
			continue
		}
		result[k] = "not-found"
		for _, id := range []string{"hehggadaopoacecdllhhajmbjkdcmajg", "odlomjlbamekndcpllcnffbgeohgkmjh"} {
			files, _ := filepath.Glob(filepath.Join(root, dir, "Extensions", id, "*", "manifest.json"))
			if len(files) > 0 {
				result[k] = "installed"
			}
		}
	}
	return result
}

func init() {
	c := &cobra.Command{Use: "browsers", Short: "检查 Chrome 扩展安装情况，生成 Skill 实时连接诊断请求", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		home, e := os.UserHomeDir()
		if e != nil {
			return e
		}
		ext := chromeInstall(home)
		if wantsJSON(c) {
			return writeJSON(c, map[string]any{"action": "browsers", "extensions": ext})
		}
		for _, k := range []string{"999", "666", "9909"} {
			fmt.Fprintf(c.OutOrStdout(), "Siting%s  ChatGPT 扩展 %s\n", k, ext[k])
		}
		live, _ := c.Flags().GetBool("live")
		if live {
			return handoff(c, browserRequest{Action: "browsers"})
		}
		fmt.Fprintln(c.OutOrStdout(), "安装不代表已连接。用 --live 在 Codex 检查实时连接。")
		return nil
	}}
	c.Flags().Bool("live", false, "启动 Codex 核对已连接浏览器")
	addJSON(c)
	authCmd.AddCommand(c, sessionCmd("login"), sessionCmd("status"))
}
