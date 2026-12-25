# CLAUDE.md

本文件是本仓库的项目规则。[AGENTS.md](./AGENTS.md) 只负责引导读取。

## 项目职责

`SeSiTing/siti-cli` 是 macOS / Linux 的个人终端工具。Go 与 Cobra 负责命令，huh 负责交互。覆盖 AI 客户端、代理与网络、隧道、端口、日志、工具诊断和升级。外部工具的业务逻辑和原生更新由各工具负责。

只改本仓库的源码。先核对 `origin`，区分旧副本、Homebrew 已安装程序与独立的 `SeSiTing/homebrew-tap`。配置来自 `~/.zshenv`、`~/.zshrc` 和 `~/.siti/{network,tunnels,profiles}/*.yaml`。

## 开发与交付

1. 在源码仓库执行 `git remote -v`、`git status -sb` 和 `git fetch --prune --tags origin`。核对项目、分支、`origin/main` 和已有改动。以最新主干为基线，保留他人的工作。
2. 改动时先跑相关测试。涉及命令、参数、权限或输出时，同步命令目录、内嵌 Skill 和测试。用临时 HOME、替身或本地测试服务器验证写入路径，不在常规测试中操作真实业务资源。凭据不得写进代码、日志或测试样例。
3. 按下文准备版本，运行 `make check`。按文件暂存，检查 `git diff --cached --check` 和 `git diff --cached`，只提交本次改动。开发命令或发布步骤变动时同步更新本文件和 [README.md](./README.md)。
4. **推送 `main` 会正式发版，文档提交也一样。** 推送前重新 fetch，核对远端基线、来源提交、完整差异和发布影响。确认本批次已获发布授权后再推送。远端有变动先复核，不强推，标签由 CI 创建。
5. 跟到发布任务结束，再执行 `git fetch --prune --tags origin`，核对远端 `main`、标签指向的提交及制品版本。在对应提交执行 `make verify-release`，报告提交、流水线链接、版本和验收结果。发布验收和本机升级分开，按需执行升级并复查。

### 常用命令

在仓库根目录使用 [Makefile](./Makefile)。需要 Git、Make、[go.mod](./go.mod) 指定的 Go 工具链和支持 `-race` 的 C 编译器。

| 命令 | 何时使用 |
|---|---|
| `make help` · `make run ARGS=version` · `make build` | 查看入口、直接运行、构建本机程序 |
| `make test` | 全量竞态测试。可用 `PKG` 指定包、`RUN` 过滤测试名 |
| `make smoke` | 临时构建，离线检查版本、命令说明和内嵌 Skill |
| `make check` | 提交前和 CI 共用的完整检查，含格式、依赖、vet、构建、竞态测试、冒烟和发布检查 |
| `make release-check` | 用本地标签离线检查版本和发布逻辑 |
| `make snapshot` | 在本地生成并校验预览包，不打标签、不上传 |
| `make verify-release` | 联网复验当前正式版，需已拉取对应标签 |

`make fmt` 会改写源码。`make tidy` 只检查依赖差异和完整性，需要更新依赖时再运行 `go mod tidy` 并检查差异。

本地构建输出 `./siti`。例如用 `make test PKG=./internal/shell RUN=TestWrapper` 复查 Shell。完整检查还需 Python 3，准备好 Bash、Zsh、Fish 和 lsof，避免真实 Shell 用例跳过。

## 版本与发布

1. **每次提交都要将 [version.go](./version.go) 的补丁号严格加一**，文档、测试也适用。同次暂存 [CHANGELOG.md](./CHANGELOG.md)，在顶部新增 `## YYYY-MM-DD — vX.Y.Z` 和变更说明。提交完成后在回复末尾追加 `→ 版本: vX.Y.Z`。
2. 默认只升补丁号。只有用户明确要求才升 minor 或 major，对应提交消息须含 `[minor-bump]` 或 `[major-bump]`，低位归零。[版本检查](./.github/release.py) 对比最新数字标签、提交和变更记录。
3. `make snapshot` 使用 GoReleaser 在 `dist/` 生成四份本地归档。[GitHub Actions](./.github/workflows/publish-on-version-bump.yml) 复用 [CI](./.github/workflows/ci.yml) 的 `make check`，通过后创建 `vX.Y.Z` 标签，发布 macOS / Linux × amd64 / arm64 的 GitHub Release 和校验和。
4. 发布任务下载四份归档，验证校验和、Shell 补全和当前平台的程序版本，再更新和回读独立 tap 的 `Formula/siti-cli.rb`。`GITHUB_TOKEN` 发布源码仓库制品，`HOMEBREW_TAP_TOKEN` 只需对 tap 仓库的 contents 写权限。复验使用已登录的 `gh` 运行 `make verify-release`。
5. 若已有标签但发布中断，重跑原任务或在 `main` 使用 [Release from Tag](./.github/workflows/release-from-tag.yml) 补发。重试复用已发布归档，旧版补发不得回退最新配方。
6. 本机用 `siti upgrade --self --dry-run` 预览，按需执行 `siti upgrade --self`。重新启动命令后用 `siti version --check --json` 和 `brew test SeSiTing/tap/siti-cli` 验证。

## 架构

### Shell 环境变更使用 exit-10 协议

- `siti init` 生成的 wrapper 用 `mktemp` 创建私有空文件，传入 `SITI_EVAL_FILE` 和 `SITI_SHELL`。
- `cmd.Execute` 保存文件路径并从环境移除，避免子进程继承。`Eval(c, lines...)` 只排队受控语句，涉及持久写入时先调用 `prepareEval(c)`。
- `Execute` 完成后返回 10，只有文件非空且返回码为 10 时，wrapper 才会加载它。子进程直接返回 10 时保留原始退出状态。
- stdout 只承载业务输出，绝不作为 Shell 脚本执行。`os.Exit` 只出现于 `main.go`。失败时 wrapper 删除临时文件并保留错误码。
- `internal/shell` 为 Bash/Zsh 和 Fish 生成对应语句，变更时同步 golden 和真实 Shell 集成测试。

- `brew update` 只对明确的瞬时网络错误重试一次；证书、权限和 tap 信任错误不得重试
- `siti ssh studio` 和内置 `siti tunnel up studio` 自动选择 `mac-studio` 或 `mac-studio-ts`，支持 `--via auto|feilian|tailscale`。同名 YAML 默认保留自定义目标，预览不探测网络。
- 内置 `blacklake-proxy` network preset 要求用户先手动连接 `blacklake`，保留当前 DHCP IPv4 和子网掩码，仅替换为 `172.16.40.2` 网关/DNS；不负责切换 Wi-Fi，可被同名 YAML 覆盖。YAML 支持 `ssid`、`ipv4.address: current` 和 `ipv4.subnet_mask: current`。`net reset` 无条件强制恢复当前 Wi-Fi service 的 DHCP/自动 DNS，active 文件不能阻止恢复

### 目录结构

```
.
├── main.go                       # os.Exit(cmd.Execute(version))
├── version.go                    # 源码自带正式版本（CI 检测 + ldflags 注入双角色）
├── go.mod / go.sum
├── Makefile
├── README.md / CHANGELOG.md / CLAUDE.md / AGENTS.md / LICENSE
├── .editorconfig / .gitignore / .goreleaser.yml
│
├── .github/workflows/
│   ├── ci.yml                    # PR 与发布共用 make check
│   ├── publish-on-version-bump.yml  # main 推送时自动发版
│   └── release-from-tag.yml      # 手动补发遗漏的 release
│
├── cmd/                          # 命令实现，每个文件一个 namespace
│   ├── root.go                   # rootCmd + Execute() + Eval(c, lines...)
│   ├── ai.go / ai_*.go           # AI 客户端切换、状态、凭证与诊断
│   ├── proxy.go                  # siti proxy on/off/git on|off/status + upgrade 代理预检
│   ├── initcmd.go                # siti init zsh|bash|fish
│   ├── version.go                # siti version
│   ├── net.go                    # siti net apply/reset/status/list/check
│   ├── ssh.go                    # Studio 登录和选路探测
│   ├── tunnel.go                 # siti tunnel up/down/status/list
│   ├── ip.go / port.go / logs.go / brew.go / upgrade*.go
│   ├── catalog.go / doctor.go / tools.go / skills.go / output.go
│   ├── config.go / run.go / profile*.go / net_diagnose.go
│   └── util.go                   # 公用工具：lookupEnv / firstNonEmpty
│
├── skills/                       # 嵌入版本匹配的操作说明和命令目录
├── integration_test.go           # 真实二进制、临时 HOME、Shell 和替身工具
├── internal/
│   ├── ai/                       # 协议探测及 ccusage 解析
│   ├── diagnose/                 # HTTPS 分段诊断
│   ├── ports/                    # TCP 监听者和进程复核
│   ├── profile/                  # 场景和引用校验
│   ├── tools/                    # 工具来源、版本与更新协议
│   ├── shell/
│   │   ├── eval.go               # Export/ExportRef/Unset/SourceIf 字符串 helper
│   │   ├── eval_test.go
│   │   ├── wrapper.go            # siti exit-10 + 当前 shell 的 Grok model 注入
│   │   ├── wrapper_test.go       # snapshot 测试（-update 刷新 golden）
│   │   └── testdata/
│   │       ├── wrapper_zsh.golden
│   │       └── wrapper_fish.golden
│   ├── config/
│   │   ├── zshrc.go              # Provider 发现、内置默认值与覆盖
│   │   ├── grok.go               # provider-specific Grok 模型入口
│   │   ├── codex.go              # Codex 全局 managed block + 备份/恢复
│   │   ├── credentials.go        # OS Keychain / Secret Service
│   │   └── *_test.go
│   ├── network/
│   │   ├── profile.go            # YAML profile 与 active 状态
│   │   ├── manager.go            # macOS networksetup 应用、恢复与验证
│   │   └── *_test.go
│   └── tunnel/
│       ├── profile.go            # SSH tunnel YAML profile 与严格校验
│       ├── manager.go            # OpenSSH ControlMaster 生命周期与端口探测
│       └── *_test.go
│
└── completions/                  # cobra 自动生成，goreleaser 也会重新生成
    ├── _siti
    ├── siti.bash
    └── siti.fish
```

故意**不存在**：`bin/`、`src/`、`scripts/`、`docs/`、`Formula/`（发布工作流只更新外部 tap 仓库里的 Formula）。

### 新增命令规范

在 `cmd/` 下新建 `<name>.go`，模板：

```go
package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
)

var fooCmd = &cobra.Command{
	Use:   "foo",
	Short: "一行描述",
	Args:  cobra.NoArgs,
	RunE: func(c *cobra.Command, args []string) error {
		fmt.Fprintln(c.OutOrStdout(), "结果")
		return nil
	},
}

func init() { rootCmd.AddCommand(fooCmd) }
```

约定：
- stdout 保留给结果，`--json` 用 `writeJSON`。参数解析或数量错误返回 2，执行失败返回 1。`run` 透传子进程状态。
- stderr 输出诊断，机器模式下最终错误使用分类和退出码，避免返回原始凭证或参数。
- 在 `cmd/catalog.go` 标注可能的影响、交互和授权要求。运行 `go run . commands --markdown > skills/siti-shared/references/commands.md` 同步目录。
- 升级预览不得刷新索引、执行更新、清理或写失败记录。原生工具只对版本检查协议通过的程序执行更新。

### AI 服务商发现

`siti ai` 内置 Ali Coding Plan / Bailian / DeepSeek / MiniMax / 智谱 / OpenRouter 的非敏感协议地址与默认模型，并从 `~/.zshenv` 和 `~/.zshrc` 解析自定义覆盖：

- `export <NAME>_ANTHROPIC_BASE_URL=...`（推荐）或 `<NAME>_BASE_URL=...` → 注册 provider `<NAME>`
- `<NAME>_API_ORIGIN` 仅作为无路径 URL 根地址供 shell 组合，不单独注册 provider
- 同名 `<NAME>_API_KEY` → AuthTokenVar；每个 provider 必须显式使用自己的 Key，不跨 provider 回退
- 同名 `<NAME>_MODEL` → ModelVar（切换时同步设置 5 个 ANTHROPIC_*_MODEL）
- 可选 `<NAME>_CHAT_COMPLETIONS_BASE_URL` → 同一 provider 启用 Grok Build；兼容旧 `<NAME>_OPENAI_BASE_URL` / `<NAME>_GROK_BASE_URL`
- Grok 默认复用 `<NAME>_API_KEY` / `<NAME>_MODEL`，可由 `<NAME>_GROK_API_KEY` / `<NAME>_GROK_MODEL` 覆盖
- Grok 首次切换时在 `~/.grok/config.toml` 自动安装无密钥的 `siti-<provider>` 模型入口
- shell wrapper 读取 `SITI_GROK_MODEL_ID`，在未显式传 `--model` 时为当前 shell 的 `grok` 注入对应模型
- Codex 仅在显式 `--client codex` / `all` 时全局修改 `$CODEX_HOME/config.toml`；写入前备份且不修改 `auth.json`
- Codex Key 通过 `siti ai credential import` 存入系统凭证库，配置使用 command-backed auth，不写明文 Key
- 自定义 Codex 映射使用 `<NAME>_RESPONSES_BASE_URL`，兼容旧 `<NAME>_CODEX_BASE_URL`；端点必须支持 Responses API
- `SITI_AI_SKIP="A,B,C"` → 跳过列表（环境变量优先于 zshrc 解析）
- `ANTHROPIC` 前缀本身被忽略（避免循环引用）

默认 `siti ai switch` 只切当前 shell 的 Claude + 可用 Grok；Codex 必须显式选择。切换前完成全部 Key、协议和 wrapper 预检，失败不修改客户端配置。

## 测试规范

- 所有 `internal/` 包**应有测试**
- `internal/shell/wrapper_test.go` 用 golden 文件做 snapshot；改 wrapper 后跑 `go test ./internal/shell -update` 刷新
- `cmd/` 的写入、预览、验收和错误路径应覆盖自动化测试。涉及真实 Shell 时用临时 HOME，外部更新与线上服务用替身或本地测试服务器。
- 提交前运行 `make check`，已覆盖 `make test && make tidy` 的全量测试和依赖检查。

## 输出风格规范（CLI 文案）

完全对齐主流 CLI（gh / cargo / ripgrep / kubectl / pnpm / bun）的纯文本+符号风格。
**不允许使用 emoji**——emoji 在不同终端宽度不一致、SSH/CI 日志会出锅、屏幕阅读器读不出。

### 符号集（仅这些，不要扩展）

| 用途 | 符号 | 示例 |
|---|---|---|
| 成功 | `✓` (U+2713) | `✓ 已切换到 minimax` |
| 失败 / 关闭 | `✗` (U+2717) | `✗ 终端代理已关闭` |
| 警告 | `!` | `! 发现 3 个端口被占用` |
| 提问 | `?` | `? 是否清理? [y/N]` |
| 处理中 / 提示箭头 | `→` | `→ 扫描端口占用...` / `→ 提示: 运行 'siti ai switch'` |
| 跳过 | `↷` 或文字 `skip` | `↷ 端口 3000` |
| 项目符号 | `•` | `• 步骤 1 失败` |
| 区块分隔 | `─` × N | `────────────────────────` |
| 资源 / 进程标签 | `[xxx]` 小写 | `[java]` `[node]` `[docker]` `[pg]` `[mysql]` `[redis]` `[py]` `[other]` |

### 文案规则

- 区块标题用纯文本：`LAN:` `WAN:` `当前代理状态:`，不用 `🌐 内网 IP:`
- 不写"花式"装饰：删除 `🍺` `🧹` `📦` `💾` `🚀` 等表情
- 时间用纯文字：`took 1.2s` 不用 `⏱`
- stdout 只输出命令结果，诊断写到 stderr。禁止混入临时 shell 语句。
- 所有现有文件已按此规范统一，新增命令必须沿用

## 编辑约束

- 不要写多行注释块；单行注释只在 *为什么* 不显然时加
- 不要为"未来需求"写抽象层；删掉就删掉
- 不要恢复 `EvalDirective` 的 error 接口模式
- 不要在 wrapper 里加 grep 白名单过滤
- 不要新增 `bin/` `src/` `scripts/` `docs/` 这些已被删除的目录

## 需要单独验证的操作

- Wi-Fi 系统写入、付费推理、真实发布与真实软件升级需要单独的受控验证。常规测试避免修改开发机和外部服务。

浏览器联调使用 `siti auth browsers --json` 和 siti-login 的 session。测试用模拟浏览器验证冲突和生产拦截，真实会话须核对目标身份。
