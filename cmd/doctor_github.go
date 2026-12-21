package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/SeSiTing/siti-cli/internal/tools"
)

func (r *report) githubChecks(g tools.GitHubStatus, err error) {
	r.GitHub = &g
	const login = "gh auth login --hostname github.com"
	switch g.Auth {
	case "authenticated":
		r.add("github.auth", "ok", "gh 已登录 github.com", "")
	case "not_installed":
		r.add("github.auth", "warning", "未安装 gh", "安装 gh 后运行 "+login)
	case "not_logged_in":
		r.add("github.auth", "warning", "gh 未登录 github.com", login)
	case "invalid":
		r.add("github.auth", "warning", "gh 认证失效", "检查 gh 当前凭据，必要时运行 "+login)
	case "unsafe_path":
		r.add("github.auth", "warning", "gh 路径或文件权限不安全", "siti tools which gh")
	default:
		r.add("github.auth", "warning", "无法确认 gh 登录态", "gh auth status --hostname github.com")
	}

	source := "gh"
	if g.Source == "anonymous" {
		source = "匿名"
	}
	value := source + " REST core 额度未知"
	status, hint := "ok", ""
	if q := g.Core; q != nil {
		value = fmt.Sprintf("%s REST core 剩余 %d/%d，%s 重置", source, q.Remaining, q.Limit, q.ResetAt.Local().Format("2006-01-02 15:04:05 MST"))
		if q.Remaining == 0 {
			status, hint = "warning", "请在额度重置后重试"
		}
	}
	if err != nil {
		status, hint = "warning", err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			hint = "查询超时，请检查网络"
		}
	}
	r.add("github.rate_limit", status, value, hint)
}
