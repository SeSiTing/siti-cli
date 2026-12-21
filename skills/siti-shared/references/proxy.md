# 代理范围

从 `siti proxy status --json` 开始，结合 `siti net diagnose github.com --json` 核对直连和已有代理路径。Git 的 URL 级代理可能覆盖全局项。

- `siti run --proxy on -- curl -I https://github.com` 只为这条命令设置回环代理。
- `siti proxy on` 和 `siti proxy off` 在用户加载 wrapper 的当前 Shell 设置或清理代理变量。默认 HTTP 和 SOCKS 使用 127.0.0.1 的 7890 端口。
- `siti proxy git off --dry-run --json` 预览长期 Git 配置的变化。只处理指向上述 HTTP 代理的两个全局键，遇到自定义或重复值会停止，URL 级设置保留。
- 系统代理、Clash 核心进程、端口监听和 TUN 分开判断。后台有进程不代表流量已接管。

避免直接打印代理环境变量或完整的 Git 配置。
