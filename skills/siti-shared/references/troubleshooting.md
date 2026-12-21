# 排查与自动化

- 用 `siti version --json` 固定版本，用 `siti schema <命令路径>` 核对参数和影响。自动化解析 stdout 和实际退出码，保留 stderr 供排查。
- 退出码 0 表示成功，1 表示执行或检查失败，2 表示 CLI 参数解析或数量错误。`siti run` 透传子进程退出码。wrapper 只在收到 10 且私有临时文件非空时加载环境变更，禁止对命令输出执行 eval。
- 需要更新 wrapper 时，在用户自己的 Bash 或 Zsh 中运行 `eval "$(siti init zsh)"`，Bash 对应换成 `bash`。Fish 使用 `siti init fish | source`。
- `siti doctor --tools --integrations --json` 可选调用另外两套工具的离线检查。旧版本缺少该协议会显示警告，先用 `siti tools which` 核对版本来源。
- 在两台主机上用相同选项生成 `doctor --json` 报告。将基线放在本机后用 `--compare <path>` 查看差异。`--strict` 将警告和差异转为失败。仅分享经核对的必要字段。
