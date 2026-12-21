---
name: siti-shared
description: 与当前 siti 二进制配套的本地诊断、预览和执行规范，由 siti 入口按需读取。
---

从离线的 `siti doctor --json` 开始。只关注某个领域时加 `--path`、`--network`、`--ai`、`--tools` 或 `--tunnel`。用 `siti doctor --github` 联网核实 gh 登录态和 REST API 额度。报告中 warning 表示需要核对，使用 `--strict` 可让警告也返回失败。

用 `siti skills read siti-shared references/<文件名>.md` 读取所需说明。

- `network` 介绍链路和 Wi-Fi 诊断。`proxy` 和 `tunnel` 分别介绍代理范围与 SSH 转发验证。
- `profile` 介绍工作场景和进程隔离。`troubleshooting` 介绍 Shell、错误码和跨机报告比较。
- `ai` 涵盖模型检测、按命令隔离及全局配置。
- `tools` 涵盖 GitHub 版本查询、升级、重复安装和 PATH 失效软链接清理。先用 `siti tools clean-links` 预览。
- `commands` 提供随本版生成的命令与影响列表。

Agent 发起的子 Shell 无法修改用户正在使用的终端。单次操作优先使用 `siti run`。不要代替用户在 Agent 的临时 Shell 中切换后声称用户终端已经生效。
