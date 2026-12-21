# 区分实际生效范围

`siti proxy status --json` 查看终端、Git、系统和 Clash 状态。`proxy off` 只清当前 Shell，URL 级的 Git 设置和 Clash TUN 应单独核对。

`siti net diagnose github.com --json` 会联网。HTTP 4xx 能说明收到了响应，不能证明账户有权限。代理路径的 DNS、TCP 时间可能属于代理端。

`siti net diff <profile>` 仅读取当前配置。应用前确认 Wi-Fi 和恢复方式，尤其是远程连接。`net reset` 强制将当前 Wi-Fi 恢复为 DHCP 和自动 DNS。

`siti tunnel status <profile>` 检查 SSH master 和本地端口。只有显式服务探测成功才能说明远端应用可响应。
