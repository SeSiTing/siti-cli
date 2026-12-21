# SSH 隧道

先检查 `siti tunnel list` 和 `siti tunnel up studio --dry-run --json`。预览只读目标和本机 master 信息，不启动 SSH 或转发连接。

配置位于 `~/.siti/tunnels/<name>.yaml`。内置 `studio` 指向 SSH alias `mac-studio`。得到授权后才能执行 `tunnel up` 或 `tunnel down`。

`siti tunnel status studio` 查看 master 和本地监听。`siti tunnel check studio --strict --json` 对配置过 URL 的本地端口发起 HTTP HEAD，不使用代理、不跟随重定向。严格检查要求 HTTP 2xx，缺失 URL 只说明本地监听状态。
