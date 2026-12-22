# 工具维护

`siti doctor --github --json` 联网检查 github.com。查看 `github.auth` 和 `github.source`，再看 `github.core.remaining`、`limit` 和 `reset_at`。未登录时检查的是匿名额度。若没有 `core`，额度未知。终端用本地时间，JSON 用 UTC。默认 `doctor` 只检查 `gh` 的安装来源，不验证登录。

`siti version --json` 离线读取本机版本。`siti version --check --json` 优先复用 `gh` 的 github.com 登录态，成功时 `source` 为 `gh`。未安装、路径不安全、未登录或认证失效时会匿名查询，`source` 为 `anonymous`。无需读取或复制令牌。收到限流错误后先看 stderr 的 `retry_at`，避免重复请求。

两项 GitHub 查询共用超时策略。`gh` 在 10 秒内没有返回任何响应时可重试一次，再等最多 5 秒。收到 HTTP 响应、外层取消或超时后停止重试。匿名查询只发一次。

`siti tools which <name>` 区分实际执行路径与同名程序。多条路径不代表可以删除其中任一份。

先运行 `siti tools clean-links --dry-run --json` 查看 PATH 目录第一层的非隐藏失效软链接。只有 `planned` 项可以移动。核准后执行 `siti tools clean-links <链接绝对路径> --apply`，省略路径会处理全部符合条件的链接。目录或链接不属于当前用户、目录权限不合适、链接循环和无法核实目标的项都跳过。不要自动提权。

执行前会再次验证。原链接移入 `~/.siti/link-backups/<批次>/`，不会删除目标。恢复时先查批次的 `manifest.json`，确认 `backup` 存在且 `path` 未被占用，再将原链接移回。处理失败时检查退出码和各项状态。

人工审核用 `siti upgrade --dry-run --verbose` 查看完整构建标识。成功、失败和跳过按阶段统计。升级前用 `siti upgrade --dry-run --json` 查看选定范围，可能访问版本服务。更新由原安装渠道负责，检查失败时不要强制改用其他安装渠道。自升级后重启命令，失败阶段可通过 `--only-failed --dry-run` 复查。

用 `--exclude self,brew:node,npm:@scope/pkg` 跳过目标或包。`--tools` 只走原生升级，包管理器安装显示 `managed_externally`。额外清理必须显式传入 `--cleanup`。

端口先用 `port who` 和 `port kill --check` 核对持有者，日志先用 `logs clean --dry-run` 查看范围。只有清理目标获准后才使用 `--yes`。

用 `siti upgrade --dry-run` 审核类型、包名、当前版本、目标版本、排除项与阶段状态。计划数不代表已成功更新数。
