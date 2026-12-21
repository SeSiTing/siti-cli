# 工作场景

场景存放在 `~/.siti/profiles/<name>.yaml`。只列出想管理的项，AI 名称引用已有服务商，凭证留在环境或系统凭证库中。

```yaml
version: 1
name: office
proxy:
  terminal: "on"
  git: "off"
ai:
  claude: ali
  grok: ali
tunnels: [studio]
```

1. `siti config check --json` 核对 YAML 和引用，再用 `siti profile diff office --json` 查看计划。
2. 单次进程使用 `siti run --profile office -- claude`。它只取终端代理和对应客户端的 AI 设置。显式的 `--ai` 和 `--proxy` 优先。
3. `siti profile apply office` 默认预览。得到切换授权后加 `--apply`。涉及网络时先确认 SSH 连接中断的恢复方式。系统网络只能选择 `network: {profile: blacklake-proxy}` 或 `network: {reset: true}`。
4. `ai.codex` 需要额外指定 `--client codex` 或 `--client all`。`profile current` 只显示当前 Shell 上次应用的场景名，实际状态仍以 `profile diff` 和 `doctor` 为准。

中途失败会按逆序尝试撤销本次已完成的更改。遇到并发修改、系统权限错误或回滚失败时先重新诊断。不要覆盖手工配置。
