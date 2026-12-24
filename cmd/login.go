package cmd

import (
	"errors"
	"fmt"
	"github.com/spf13/cobra"
	"os"
	"strings"
)

type loginPlan struct {
	Profile  string `json:"profile,omitempty"`
	Browser  string `json:"browser"`
	Origin   string `json:"origin"`
	Hint     string `json:"hint"`
	Source   string `json:"source"`
	Fallback string `json:"fallback,omitempty"`
	Review   bool   `json:"reviewRequired"`
	Role     string `json:"role,omitempty"`
}

func planLogin(home, browser string, args []string, role string) (loginPlan, error) {
	var p loginPlan
	bad := errors.New("请指定已知服务、账号别名及 iab 或 chrome 浏览器")
	if browser != "iab" && browser != "chrome" {
		return p, bad
	}
	p.Browser = browser
	if browser == "chrome" {
		p.Profile = "999"
	}
	if len(args) == 2 && role == "" {
		service, alias := args[0], args[1]
		switch service {
		case "google":
			p.Origin = "https://accounts.google.com"
			p.Hint = "Google "
		case "apple":
			p.Origin = "https://account.apple.com"
			p.Hint = "Apple "
		case "alimail":
			p.Origin = "https://qiye.aliyun.com"
			p.Hint = "阿里邮箱 "
		case "alimail-sso":
			p.Origin = "https://mailsso.mxhichina.com"
			p.Hint = "阿里邮箱 "
		default:
			return p, bad
		}
		if !safeAlias.MatchString(alias) {
			return p, bad
		}
		p.Hint += alias
		if service == "alimail-sso" {
			p.Hint += " SSO"
		}
		if service == "alimail" && alias == "SH" {
			p.Hint += " 网页"
		}
		p.Source = "apple"
		return p, nil
	}
	if len(args) != 3 {
		return p, bad
	}
	product, env, tenant := args[0], args[1], args[2]
	rows, err := authIndex(home, product)
	if err != nil {
		return p, err
	}
	v, err := selectAuth(rows, env, tenant, role)
	if err != nil {
		return p, err
	}
	suffix := map[string]string{"feat": "v3feature", "test": "v3test", "pre": "v3pre"}[env]
	host := map[string]string{"feat": "v3-feature", "test": "v3-test", "pre": "v3pre-ali", "ali": "v3-ali", "hw": "v3-hw"}[env]
	if host == "" {
		return p, bad
	}
	if product != "v3" {
		if v.Review {
			host = "xiaojiang-code-web"
			if env == "hw" {
				host = "hw-" + host
			}
			if product == "agent" {
				host = strings.Replace(host, "code-web", "agent", 1)
			}
		} else {
			host = map[string]string{"code": "xiaojiang-code-web-", "agent": "xiaojiang-agent-", "usage": "ai-usage-"}[product] + suffix
		}
	}
	p.Origin = "https://" + host + ".blacklake.cn"
	p.Source = v.Source
	p.Fallback = v.Fallback
	p.Review = v.Review
	p.Role = v.Role
	p.Hint = "V3 " + env + " " + tenant
	return p, nil
}
func init() {
	c := &cobra.Command{Use: "plan <service> <alias> | <product> <env> <tenant>", Short: "生成浏览器登录计划，不访问网站", Args: cobra.RangeArgs(2, 3), RunE: func(c *cobra.Command, args []string) error {
		home, e := os.UserHomeDir()
		if e != nil {
			return e
		}
		b, _ := c.Flags().GetString("browser")
		r, _ := c.Flags().GetString("role")
		p, e := planLogin(home, b, args, r)
		if e != nil {
			return e
		}
		if c.Flags().Changed("profile") {
			profile, _ := c.Flags().GetString("profile")
			if b != "chrome" || (profile != "999" && profile != "666" && profile != "9909") {
				return errors.New("--profile 仅支持 chrome 的 999、666 或 9909")
			}
			p.Profile = profile
		}
		if wantsJSON(c) {
			return writeJSON(c, p)
		}
		if p.Profile != "" {
			b += "(" + p.Profile + ")"
		}
		if p.Fallback != "" {
			p.Source += " → " + p.Fallback
		}
		fmt.Fprintf(c.OutOrStdout(), "%s %s · %s %s · %s · review=%t\n", p.Browser, p.Origin, p.Hint, p.Role, p.Source, p.Review)
		return nil
	}}
	c.Flags().String("profile", "", "Chrome 资料 999（默认）、666 或 9909")
	c.Flags().String("browser", "iab", "默认复用当前客户端内置浏览器（iab，如 Codex 右侧）；显式指定 chrome 才使用外部浏览器")
	c.Flags().String("role", "", "黑湖角色别名")
	addJSON(c)
	authCmd.AddCommand(c)
}
