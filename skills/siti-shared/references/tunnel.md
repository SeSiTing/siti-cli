# SSH 隧道

先检查 `siti tunnel list` 和 `siti tunnel up studio --dry-run --json`。预览只读目标和本机 master 信息，不启动 SSH 或转发连接。

配置位于 `~/.siti/tunnels/<name>.yaml`。`siti ssh studio --check --json` 仅探测 SSH 标识耗时。登录用 `siti ssh studio`，启动隧道用 `siti tunnel up studio`。两者默认自动选路，支持 `--via auto`、`--via feilian`（mac-studio）和 `--via tailscale`（mac-studio-ts）。同名 YAML 默认保留目标，显式 --via 可覆盖本次目标。手动登录不探测其他路径。已有隧道按实际路径复用，切换须先关闭。得到授权后才能执行 `tunnel up` 或 `tunnel down`。

`siti tunnel status studio` 查看 master 和本地监听。`siti tunnel check studio --strict --json` 对配置过 URL 的本地端口发起 HTTP HEAD，不使用代理、不跟随重定向。严格检查要求 HTTP 2xx，缺失 URL 只说明本地监听状态。
