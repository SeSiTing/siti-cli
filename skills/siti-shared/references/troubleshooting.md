# 排查与自动化

- 用 `siti version --json` 固定版本，用 `siti schema <命令路径>` 核对参数和影响。自动化解析 stdout 和实际退出码，保留 stderr 供排查。
- `siti version --check --json` 返回 `github_rate_limited` 时，按 `retry_at`（如有，UTC）等待。用 `siti doctor --github --json` 查看实际认证来源、剩余额度和重置时间。如果未登录，可运行 `gh auth login --hostname github.com`。不要把令牌放入诊断输出。
- `siti version --check --json` 返回 `timeout` 时，检查网络或代理。`siti doctor --github` 和版本查询各自建立连接，一项通过不保证下一项也能连通。联合验收应记录每一步的耗时、退出码、失败检查项和错误码，不要输出原始凭据或响应。
- 退出码 0 表示成功，1 表示执行或检查失败，2 表示 CLI 参数解析或数量错误。`siti run` 透传子进程退出码。wrapper 只在收到 10 且私有临时文件非空时加载环境变更，禁止对命令输出执行 eval。
- 需要更新 wrapper 时，在用户自己的 Bash 或 Zsh 中运行 `eval "$(siti init zsh)"`，Bash 对应换成 `bash`。Fish 使用 `siti init fish | source`。
- 用 `siti doctor --path --strict --json` 单独检查 PATH 目录、目录软链接目标及上级目录。遇到 `unsafe_path` 时先排查空项、相对路径、访问错误和对所有用户可写的目录。确认目录用途和归属后再处理，避免递归修改权限。缺失目录和受系统限制的目录会标为 `skipped`。
- `path.broken_link.*` 表示已确认软链接目标缺失，可用 `siti tools clean-links` 预览。`path.link_skipped.*` 表示无法核实，保留原链接。失效链接警告不影响其他安全路径上的探测。
- `siti doctor --tools --integrations --json` 可选调用另外两套工具的离线检查。旧版本缺少该协议会显示警告，先用 `siti tools which` 核对版本来源。
- 在两台主机上用相同选项生成离线 `doctor --json` 报告。`--github` 联网报告不能用于 `--compare`。将基线放在本机后用 `--compare <path>` 查看差异。`--strict` 将警告和差异转为失败。仅分享经核对的必要字段。
