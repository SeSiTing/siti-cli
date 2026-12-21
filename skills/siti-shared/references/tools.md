# 工具维护

`siti tools which <name>` 区分实际执行路径与同名程序。多条路径不代表可以删除其中任一份。

升级前用 `siti upgrade --dry-run --json` 查看选定范围，可能访问版本服务。更新由原安装渠道负责，检查失败时不要强制改用其他安装渠道。自升级后重启命令，失败阶段可通过 `--only-failed --dry-run` 复查。

用 `--exclude self,brew:node,npm:@scope/pkg` 跳过目标或包。`--tools` 只走原生升级，包管理器安装显示 `managed_externally`。额外清理必须显式传入 `--cleanup`。

端口先用 `port who` 和 `port kill --check` 核对持有者，日志先用 `logs clean --dry-run` 查看范围。只有清理目标获准后才使用 `--yes`。
