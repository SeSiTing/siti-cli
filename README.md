# siti-cli

在 macOS 和 Linux 上管理本机开发环境，包括 AI 客户端、终端代理、隧道、端口、工作场景和工具升级。系统 Wi-Fi 配置需要 macOS。

[![CI](https://github.com/SeSiTing/siti-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/SeSiTing/siti-cli/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

## 安装

通过 Homebrew tap 安装：

```bash
brew install SeSiTing/tap/siti-cli
```

或分两步：

```bash
brew tap SeSiTing/tap
brew install siti-cli
```

需要让 `ai switch`、`profile apply` 或 `proxy on` 修改当前终端时，先加载 shell wrapper。升级后重新加载，以使用新版退出码处理。

```bash
siti init zsh --auto
source ~/.zshrc
```

bash / fish 把 `zsh` 替换为对应名称即可。

## 先查看本机状态

```bash
siti status                            # 本机概览
siti statusline                        # 适合提示符
siti doctor --json                     # 本地诊断，默认不访问业务服务
siti doctor --path --strict            # 检查 PATH 权限和失效软链接，发现警告时返回 1
siti doctor --tools --integrations      # 可选调用已安装的 bl-ops 和 coder-cli 的离线检查
siti doctor --github                   # 联网核实 gh 登录态、剩余额度和重置时间
siti doctor --github --strict --json   # 有警告时返回 1，完整报告仍写入 stdout
siti config check --strict             # 检查配置和引用
siti ip --local                        # 不查询公网 IP
siti tools list                        # 工具来源、版本、重复安装
siti tools which coder-cli
siti tools doctor
```

`siti doctor` 默认检查 PATH 目录、目录软链接的目标和沿途上级目录。发现对所有用户可写的目录、空项、相对路径或无法核实的路径时会报警，跳过依赖 PATH 的外部探测。加 `--path` 可单独查看详情，包括已跳过的缺失目录和系统限制写入的目录。检查只读，不会修改权限。

两台电脑分别执行 `siti doctor --json`，把一份报告转移到另一台后运行 `siti doctor --compare baseline.json --json`。比较同一组参数的报告。默认警告不影响退出码，`--strict` 让差异或警告也返回失败。

### 检查 GitHub 登录态和 API 额度

默认诊断只检查 `gh` 的安装来源，`siti doctor --github` 才联网。它复用 `siti version --check` 的认证方式，访问 [GitHub 额度接口](https://docs.github.com/en/rest/rate-limit/rate-limit)，显示版本查询使用的 REST `core` 额度。搜索和 GraphQL 有各自的额度。

未安装 `gh`、未登录或凭据失效时会显示匿名额度和登录提示。PATH 存在写入风险时跳过探测。网络错误会标为无法确认。登录不可用、额度耗尽或查询失败均会产生警告。

`--json` 报告中的 `github.auth` 和 `github.source` 分别描述登录态和查询来源。`github.core` 给出 `remaining`、`limit` 和 UTC 时间 `reset_at`。查不到额度时省略 `core`，避免与剩余 0 次混淆。限流且已知重试时间时增加 `github.retry_at`。联网报告标记为 `offline: false`，不可用于 `--compare`。

### 清理 PATH 里的失效软链接

`siti doctor`、`siti doctor --path` 和 `siti doctor --tools` 会检查 PATH 各绝对目录第一层的非隐藏软链接。确认目标不存在时报告 `path.broken_link.*`。链接循环、访问受限等无法核实的情况会在 `--path` 中标为 `skipped`。重复安装请用 `siti tools which <工具名>` 单独核对。

```bash
siti tools clean-links                               # 默认只预览
siti tools clean-links --dry-run --json              # 查看可清理项和跳过原因
siti tools clean-links "$HOME/.local/bin/old" --apply # 只处理指定链接
siti tools clean-links --apply                       # 处理所有符合条件的链接
```

仅处理当前用户拥有的链接和目录，跳过共享可写、不可写或路径权限有风险的目录。执行前重新核对目录、链接和目标。原链接移至 `~/.siti/link-backups/<批次>/`，目标文件不动。恢复时对照批次内的 `manifest.json`，确认原位置空闲后将 `backup` 移回 `path`。跨文件系统移动失败时原链接保留。

## 升级由原安装渠道负责

```bash
siti version --check                   # 优先通过 gh 查询 GitHub 正式版和更新说明
siti version --check --json            # source 显示 gh 或 anonymous
siti upgrade --dry-run                 # 审核版本变化与跨主版本提示
siti upgrade --dry-run --verbose       # 展开完整构建标识
siti upgrade --dry-run --json          # 默认 self + brew + npm
siti upgrade --all --dry-run           # 额外包含已安装的 bl-ops 和 coder-cli
siti upgrade --tools                   # 只更新原生安装的两种工具
siti upgrade --bl-ops                  # 单独检查、更新、复核版本
siti upgrade --coder-cli
siti upgrade --only-failed --dry-run   # 上次仍未解决的失败阶段
siti upgrade --all --exclude self,brew:node,npm:@scope/pkg --dry-run
siti brew up --dry-run                 # 共用 Homebrew 实现
siti upgrade --self                    # 只升级自身
brew uninstall siti-cli
```

`siti version` 默认离线。加 `--check` 后优先调用本机 [`gh api`](https://cli.github.com/manual/gh_api) 查询 `github.com`，认证由 `gh` 处理。无需为 siti 单独配置令牌。未安装 `gh`、程序路径不安全、未登录或认证失效时，自动回退到公开接口查询一次。

`siti version --check` 和 `siti doctor --github` 调用 `gh` 时，首轮超时为 10 秒。仅在超时且没有收到任何响应时，重新调用一次 `gh`，额外最多等待 5 秒。外层命令取消或超时后停止，匿名查询不重试。

收到 GitHub 限流响应后停止请求。匿名额度不足时可用 `gh auth login --hostname github.com` 登录。使用 `--json` 时，限流错误输出到 stderr，错误码为 `github_rate_limited`。如服务端提供了重试时间，`retry_at` 为 UTC 时间。

预览可以访问版本服务，Homebrew 只用本地索引。预览不会更新索引、安装、清理或保存失败记录。正式升级跳过固定版本的软件包，npm 使用 `wanted`。升级自身后按提示重跑剩余目标。只有显式 `--cleanup` 才会在成功升级并验证后额外执行 `brew autoremove` 和 `brew cleanup --prune=all`。

`bl-ops` 和 `coder-cli` 是可选工具。原生安装用各自的 `update --check` 和 `update`，版本或协议异常时停止该阶段。通过包管理器安装的版本不走原生更新，也不会自动安装 Python 副本。

## 预览端口、日志和网络操作

```bash
siti port list --dev --json
siti port who 3000                     # TCP 监听者、工作树与分支
siti port watch 3000 --count 3
siti port free 3000                    # 尝试绑定后立即释放
siti port next 3000
siti port kill 3000 --check
siti logs clean --older-than 7d --min-size 10M --dry-run
siti proxy status --json
siti proxy git off --dry-run
siti net diagnose github.com --json
siti net diagnose --preset brew
siti net diff blacklake-proxy
siti tunnel up studio --dry-run
siti tunnel check studio --strict
```

`port kill` 只选择 TCP 监听者，确认后发送 TERM。只有传入 `--force` 才可能在等待和再次核对进程后发送 KILL。`--all` 要求逐个确认，`--yes` 必须指定端口或端口组。`logs clean` 递归检查当前目录的 `*.log`，跳过符号链接和 Git 元数据。脚本实际清理必须限定目标并显式传入 `--yes`。

## 单次命令和工作场景

```bash
siti run --ai ali --proxy on -- claude
siti run --ai bailian -- codex --version
siti config edit profile office
siti profile diff office --json
siti run --profile office -- claude
siti profile apply office              # 默认只预览
siti profile apply office --apply      # 应用到当前终端和选定的持久目标
siti profile current
```

`config edit` 通过 `VISUAL` 或 `EDITOR` 编辑草稿，校验后替换。`~/.siti/profiles/office.yaml` 的最小示例为

```yaml
version: 1
name: office
proxy:
  terminal: "on"
ai:
  claude: ali
```

`run` 仅将终端代理和对应客户端的 AI 设置传给子进程，透传退出码。场景还支持 Git 全局代理、网络和 SSH 隧道。`profile apply` 执行前检查配置，失败时按逆序尝试回滚本次变更。Codex 全局配置另需 `--client codex` 或 `--client all`。详见[场景字段和限制](skills/siti-shared/references/profile.md)。

## AI 健康检查和使用量

```bash
siti ai list
siti ai current --json
siti ai doctor
siti ai health --provider ali          # 只做本地配置检查
siti ai health --provider ali --network
siti ai test                           # 当前 Claude 的匿名网络检查
siti ai recommend
siti ai switch --best --dry-run
siti ai history
siti ai rollback --dry-run
siti ai usage --today --client claude
siti ai usage --month --project --top 5
```

`--network` 使用匿名 HEAD。只有 `--live` 才发起带凭证、可能计费的实际推理。`ai health --live` 要求指定服务商和单个客户端。`ai recommend` 依据本地配置、凭证和 `SITI_AI_PREFER`，不判断服务延迟或价格。

`ai usage` 调用已安装的 `ccusage` 20 或更高版本，离线读取本机用量。费用是估算值。`--provider` 只使用报告中明确提供的信息，缺失时归入 `unknown`。`--project` 目前仅用于 Claude。

## 自动化和 Agent

```bash
siti commands
siti schema profile apply
siti skills list
siti skills read siti-shared references/network.md
siti skills install --dir "$HOME/.codex/skills" --dry-run
```

[命令目录](skills/siti-shared/references/commands.md)列出每条命令可能产生的影响。机器调用时通过 `schema` 核对选项和输出格式。`--json` 将结果写到 stdout，`port watch --json` 每次采样输出一行。退出码 0 表示成功，1 表示检查或执行失败，2 表示命令行解析或参数数量错误。外部程序的日志可能出现在 stderr。`run` 透传子进程的输出和退出码。

## 终端代理和 Git 代理

日常在 Clash Verge 和软路由之间切换时，只需使用 `siti proxy on/off`：终端环境代理会同时供 Git、Homebrew 和 curl 使用。`siti proxy git on/off` 是持久配置，仅影响 Git，通常无需开启；`siti upgrade` 检测到只开启 Git 代理时会明确提示正确的切换命令。

`siti upgrade` 会在运行 Homebrew 或 Git 更新前检查本地代理端口。若 Git 或终端代理指向未监听的 `localhost` / `127.0.0.1`，升级会在修改任何配置前停止，并根据来源提示运行 `siti proxy off` 或 `siti proxy git off`。只会调整本工具使用的全局代理值，遇到自定义值或重复项会提示手工核对。

`siti upgrade` 和 `siti brew up` 遇到 DNS、连接超时、TLS syscall、HTTP 429/5xx 等明确的临时网络错误时，会等待 1 秒后自动重试一次 `brew update`。证书校验、权限、tap 信任和其他永久性错误不会重试。

## 网络配置

`siti net` 在 macOS 上通过 `networksetup` 管理网络 profile。`blacklake-proxy` 带有内置默认值；个人网络参数建议保存在 `~/.siti/network/blacklake-proxy.yaml`，同名文件会覆盖内置 preset，参数变化时无需升级 siti。

`address: current` 和 `subnet_mask: current` 表示保留当前 DHCP 获取的 IPv4 和子网掩码。执行前需要先在系统 Wi-Fi 中手动连接 `blacklake`；`siti` 不负责切换 Wi-Fi，只确认当前地址可以直接访问 profile 网关，然后替换网关和 DNS：

```yaml
# ~/.siti/network/blacklake-proxy.yaml
version: 1
interface: wifi
ssid: blacklake

ipv4:
  address: current
  subnet_mask: current
  gateway: 172.16.40.2

dns:
  - 172.16.40.2
```

```bash
siti net apply blacklake-proxy
siti net status
siti net reset
```

需要固定本机地址的其他 profile 也可以存放在 `~/.siti/network/`，例如：

```yaml
# ~/.siti/network/test-network.yaml
version: 1
interface: wifi

ipv4:
  address: 172.16.40.100
  subnet_mask: 255.255.255.0
  gateway: 172.16.40.2

dns:
  - 172.16.40.2
```

当前地址无法直接访问 profile 网关时，命令会在提权和修改网络配置前停止，并提示先手动连接 profile 标注的 Wi-Fi。应用和恢复 IPv4/DNS 配置时，命令会通过 `sudo` 请求授权。

程序会自动查找 Wi-Fi 对应的 device 和 network service，不依赖 service 名称必须为 `Wi-Fi`。`reset` 不依赖 siti active 状态，每次都会强制把当前 Wi-Fi service 恢复为 DHCP 和自动 DNS，并清除残留 active 文件；不会切换 SSID。

## Studio SSH 与隧道选路

```bash
siti ssh studio --check             # 仅测速，可加 --json
siti ssh studio                     # 自动选择
siti ssh studio --via feilian       # 固定飞连
siti ssh studio --via tailscale     # 固定 Tailscale
siti tunnel up studio --via auto    # 隧道同样支持 feilian 和 tailscale
```

在 OpenSSH 中配置飞连别名 `mac-studio` 和 Tailscale 别名 `mac-studio-ts`，并预先核实主机指纹。自动模式通过 `ssh -G` 读取地址和端口，并行探测 SSH 标识。探测 Tailscale 前尝试用 `tailscale ping` 建立直连。仅一路可用时选择该路线，两路都可用时，Tailscale 快超过 10 ms 才优先选择它。指标是建连到收到 SSH 标识的耗时，不含认证；JSON 中 -1 表示不可用。

`--via feilian` 和 `--via tailscale` 直接使用指定别名，支持需要 ProxyJump 的配置。自动探测跳过代理目标。登录失败不切换身份或重试另一条路线。已有隧道不会自动重连，切换前先执行 `siti tunnel down studio`。预览 `--dry-run` 不测速。自定义 studio.yaml 默认保留原目标，显式传入 `--via` 时只覆盖本次目标，转发规则不变。

## SSH tunnel

`siti tunnel` 使用系统 OpenSSH 和已有的 `~/.ssh/config`，在后台管理仅绑定本机回环地址的 SSH 本地端口转发。内置 Studio 默认自动选路：

```bash
siti tunnel up studio
siti tunnel status studio
siti tunnel down studio
```

内置 `studio` preset 包含 OpenClaw `19010→9010` 和 Hermes `19119→9119`。需要覆盖目标或端口时，在 `~/.siti/tunnels/` 创建同名 profile，用户配置优先：

```yaml
# ~/.siti/tunnels/studio.yaml
version: 1
target: mac-studio

forwards:
  - name: openclaw
    local_port: 19010
    remote_port: 9010
    url: http://127.0.0.1:19010/

  - name: hermes
    local_port: 19119
    remote_port: 9119
    url: http://127.0.0.1:19119/
```

`remote_host` 默认为远端 `127.0.0.1`。`target` 使用平时可以直接传给 `ssh` 的别名或 `user@host`；端口、跳板机、密钥等连接细节继续放在 OpenSSH 配置中，不写入 tunnel profile。

`up` 使用 profile 专属 ControlSocket 后台运行，不占用当前终端；重复执行是幂等的。启动前会检查本地端口冲突，固定使用 `127.0.0.1` 本地绑定，并启用 SSH keepalive 与 `ExitOnForwardFailure`。`down` 只关闭对应 profile 的 SSH master，不影响其他 SSH 会话。

Tunnel 只负责转发，不会启动或重启远端服务。交互终端中的 Dashboard URL 可直接点击；重定向和 CI 输出保持纯文本。`SSH 转发就绪` 表示本地转发端口可建立 TCP 连接，不代表应用认证或业务请求一定成功。Profile URL 必须指向本机 loopback，且不允许携带凭证或 query 参数。

## AI 服务商配置

Ali Coding Plan、百炼 Bailian 和 DeepSeek Anthropic 的非敏感地址与默认模型已内置，通常只需配置服务商级 API Key：

```bash
export ALI_API_KEY="sk-sp-..."     # Coding Plan
export BAILIAN_API_KEY="sk-..."    # 百炼按量付费 / Token Plan
export DEEPSEEK_API_KEY="sk-..."    # DeepSeek Anthropic

# 可选覆盖；不设置时使用 qwen3.8-max
export ALI_MODEL="qwen3.8-max"
export BAILIAN_MODEL="qwen3.8-max"
export DEEPSEEK_MODEL="deepseek-v4-pro"

# 跳过列表（逗号分隔，大写名称）
export SITI_AI_SKIP="OPENAI,OPENROUTER"
```

建议保护包含密钥的配置文件：

```bash
chmod 600 ~/.zshenv
```

默认命令只修改当前 shell，不碰 Codex：

```bash
siti ai switch ali                  # Claude + Grok
siti ai switch deepseek --client claude
siti ai switch ali --client claude
siti ai switch ali --client grok
```

Grok 的无密钥模型入口会在首次切换时自动写入 `~/.grok/config.toml`。shell wrapper 会让当前 Shell 中启动的 `grok` 自动使用 `siti-ali` 等对应入口；显式传入 `grok --model ...` 时以用户参数为准。协议地址使用 `ALI_CHAT_COMPLETIONS_BASE_URL`；只有 Key 或模型确实不同时，才使用 `ALI_GROK_API_KEY`、`ALI_GROK_MODEL` 等客户端专属覆盖。

Codex 必须显式全局切换。先把 Key 从环境变量导入 macOS Keychain / Linux Secret Service，再切换：

```bash
siti ai credential import bailian --from-env BAILIAN_API_KEY
siti ai switch bailian --client codex
```

该命令只管理 `~/.codex/config.toml` 中带 `siti-cli` 标记的区块，写入前备份，不修改 `auth.json`。它会影响 Codex CLI、Desktop 和 IDE，已运行的 Codex 需要重启。Ali Coding Plan 不支持 Codex 所需的 Responses API，因此 `siti ai switch ali --client codex` 会在修改前明确拒绝；Bailian Responses-compatible 端点可以直接使用。若已有 Responses 转换路由，可显式设置 `ALI_RESPONSES_BASE_URL` 启用 Ali 的 Codex 映射。

自定义服务商可用 `<NAME>_API_ORIGIN` 保存无路径的 `scheme + host + 可选端口`，再派生协议地址；`API_ORIGIN` 只用于组合，不会单独注册 provider。Claude 使用 `<NAME>_ANTHROPIC_BASE_URL`，Grok 使用 `<NAME>_CHAT_COMPLETIONS_BASE_URL`，Codex 只使用明确支持 Responses 的 `<NAME>_RESPONSES_BASE_URL`。Key 与模型统一使用 `<NAME>_API_KEY`、`<NAME>_MODEL`，不跨 provider 回退。旧的 `<NAME>_BASE_URL`、`<NAME>_OPENAI_BASE_URL`、`<NAME>_GROK_BASE_URL`、`<NAME>_CODEX_BASE_URL` 继续兼容读取。

## 工作机制

部分命令需要修改父 shell 环境变量（`ai switch` / `proxy on/off`），通过 **exit 10 协议**实现：

1. wrapper 创建私有临时文件，通过 `SITI_EVAL_FILE` 传给当前进程。
2. Go 命令在写入客户端配置前校验文件并准备 shell 语句。子进程不会继承该路径。
3. wrapper 只在进程返回 10 且文件非空时加载该文件，然后移除它。stdout 保留给命令结果。

详见 [CLAUDE.md](./CLAUDE.md) 的"架构"小节。

## 开发和发布

```sh
make help
make run ARGS=version
make build
make test PKG=. RUN=TestCLI/json-error
make check
make snapshot
make verify-release
```

日常用 `make test` 跑测试，可以按包和用例名筛选。`make smoke` 在临时目录里验证本机程序。`make check` 和 CI 执行同一套完整检查，包含格式、依赖、静态分析、构建、竞态测试和发布脚本。`make tidy` 只检查差异，依赖确实需要更新时再运行 `go mod tidy`。

本地构建输出 `./siti`。提交前更新 `version.go` 的补丁号和 `CHANGELOG.md`。`make release-check` 离线检查版本与发布规则。`make snapshot` 用 GoReleaser 在 `dist/` 生成四份快照以及校验和，保留现有 Git 标签和远端发布。

推送到 `main` 后，GitHub Actions 检查通过才会打标签并发布。发布任务回读四份归档，在当前平台运行已发布的程序，然后同步并复核 Homebrew 配方。要复验最新版，先执行 `git fetch --tags origin`，在对应提交运行 `make verify-release`，需要已登录的 `gh`。重跑已有正式版本会复用远端归档。

完整开发指南、目录结构、新增命令规范见 [CLAUDE.md](./CLAUDE.md)。

## 链接

- [更新日志](CHANGELOG.md)
- [Issues](https://github.com/SeSiTing/siti-cli/issues) · [Pull Requests](https://github.com/SeSiTing/siti-cli/pulls)

MIT License — 见 [LICENSE](LICENSE)。

## 黑湖登录目标

`siti auth doctor [product] --json` 汇总本机 blacklake-login 核验表，`siti auth list [product]` 查看各目标状态。产品默认 v3，另支持 code、agent、usage。usage 只参考 V3 身份，仍需验证业务页。用 `siti auth resolve v3 test 001 --role QA --json` 选择唯一候选。环境为 feat、test、pre、ali、hw。工厂号按字符串精确匹配。

V3 非生产环境在临时个人设置页打开头像 → 切换账号，仅读取「当前账号」紧邻卡片，禁止点击切换按钮。账号与个人设置一致、工厂号唯一时才返回 tenant 和 evidence=current-account。identity-matched 表示页面工厂号与台账角色均匹配，identity-conflict 停止换号。无证据时不能将 candidates 当作页面工厂号。

用 `siti auth login` 打开选厂列表，按 / 搜索、方向键选择、回车确认。也可用 `siti auth login 694 --env feat --role ZMG`。最近选择只在交互时按产品保存环境、工厂号和角色到 ~/.siti/auth/recent-产品.json，不代表已登录。默认内置，--profile 999、666 或 9909 指定 Chrome。用 `siti auth status` 检查选定资料已有的 V3 页面，非生产必要时打开临时个人设置页核实账号。用 `siti auth browsers` 查 macOS 的 ChatGPT 扩展安装情况，--live 核对实时连接。终端 login、status 和 browsers --live 启动交互式 Codex，需要可用的 Codex CLI、Skill 和浏览器服务，可能产生模型用量。新会话无法保证访问原会话的内置标签。--json 只输出本机请求供当前 Skill 执行，不启动模型、不代表执行结果。

工厂快捷选择用 `siti auth search 694 --env feat --json` 或 `siti auth search "工厂名片段" --json`。按工厂号前缀或名称片段匹配，可用 --product 指定产品。只列可用候选。多项时让用户选择环境、完整工厂号及角色，唯一且符合任务时用完整值生成 auth plan 并核对当前会话。无匹配不猜测，生产审批不变。

核验表位于 `~/.codex/skills/blacklake-login/references/account-status.json`。默认沿用 accounts。可在权限 0700 的 `~/.siti/auth` 下创建权限 0600 的 profiles.json，按环境、工厂和角色限定允许的来源。以下仅为示例，启用后未列出的组合全部禁用。

```json
[{"env":"test","tenant":"001","role":"QA","source":"apple"}]
```

来源可选 apple、accounts、disabled。CLI 不读取密码。支持联动的本机 blacklake-login 进程设置 `SITI_AUTH_BIN` 为可信 siti 可执行文件绝对路径后才会使用该规则。apple 停在系统自动填充交接，accounts 由 Skill 按原配置再次校验身份。候选不代表已登录。生产新登录、恢复和换票仍逐次审批。

可选的 `~/.siti/auth/apple-targets.json` 是非生产 Apple 映射数组，每项包含 env（feat 或 test）、tenant、role 和 Skill 的 identity 标识。先按任务核对环境、工厂、账号和角色，匹配才复用。身份冲突或需求不明时让用户选择复用、换账号、换浏览器或无痕打开，未经同意不覆盖会话。黑湖登录失效优先用 blacklake-login 本地脚本，只有已核验的非生产映射且本地目标缺失或客户端不支持脚本时才用 Apple 原生填充兜底。显式来源限制优先。身份变化、登录失败、MFA 和审批不能触发换源重试。相同目标按身份核对后合并，仅有映射的目标保持未核验。显式 profiles.json 白名单优先。映射文件仅限本机用户读取。

## 浏览器登录与密码检查

用 `siti skills install --name siti-login --dir ~/.codex/skills` 安装入口。用 `siti auth plan google 666 --browser chrome --json` 或 `siti auth plan v3 feat 001 --role QA` 生成计划。页面测试和登录默认优先复用当前客户端的内置浏览器（如 Codex 右侧浏览器）。内置不可用或身份冲突时先说明，未经用户指定不切换到外部浏览器。CLI 不接管浏览器，Skill 在客户端核对会话、域名与登录结果。Apple 来源依赖原生填充，遇到不支持的客户端需人工交接。黑湖需要另装 blacklake-login 及核验表。

macOS 打开已解锁的中文密码 App，选择全部并清空搜索。运行 `siti passwords audit --html ~/password-review.html`，需要 Swift 和辅助功能权限，扫描期间勿切换条目。报告只显示允许的标题格式，未识别警告不代表安全。快照编号仅限当次有效。重复按单网站与用户名匹配，多站点需另核。报告不覆盖已有文件，不修改密码库。

用 `siti passwords title apple 666 --region 美区` 预览短标题。登录适配器可用 `node --test skills/siti-login/browser.test.mjs` 离线验证。

默认顺序为当前内置浏览器 > Siting999 > Siting666 / Siting9909 / 无痕。末级按任务选择，换浏览器、换身份或开无痕须有明确授权。用 `siti auth plan google 666 --browser chrome --profile 666` 指定 Siting666。资料编号与网站账号相互独立。
