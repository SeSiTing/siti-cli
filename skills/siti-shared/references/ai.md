# AI 客户端

`siti ai health --provider <name>` 默认检查本地配置。`--network` 只做不带密钥的 HEAD 请求。`--live` 会携带所选客户端的凭证并可能产生推理费用，需确认用户希望真实调用。不要打印密钥或运行内部 credential-helper。

`siti run --ai <name> -- claude` 只影响子进程。`ai recommend` 依据本机配置与 `SITI_AI_PREFER` 排序，不发起测试。`ai usage` 使用已安装的 ccusage 离线估算，缺少服务商字段时显示 unknown。

`ai history` 显示本次 Shell 的切换记录，`ai rollback --dry-run` 预览用当前凭证恢复服务商。`ai rollback --client codex` 仅在配置和备份与原记录一致时恢复该配置路径的字节内容。

显式选择 `ai switch --client codex` 会修改全局配置。Grok 单次运行需要先有匹配的模型入口。
