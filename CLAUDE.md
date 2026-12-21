# CLAUDE.md

本文件是项目对所有 AI 编码助手的**唯一真源**（Codex/Cursor/Aider/Copilot 通过 [AGENTS.md](./AGENTS.md) 指向这里）。
人类开发者也应优先读本文件再动手。

---

## 项目概述

`siti-cli` 是一个 macOS / Linux 个人命令行工具集，Go + Cobra 实现，通过 Homebrew tap 分发，由 goreleaser 自动发布。
功能：AI 服务商切换、终端代理开关、固定网络配置、SSH tunnel、端口清理、网络检测、IP 查看、日志清理、Homebrew 升级。

## 技术栈

| 领域 | 选型 |
|---|---|
| 语言 | Go 1.26.2+（以 `go.mod` 为准） |
| CLI 框架 | [spf13/cobra](https://github.com/spf13/cobra) |
| 交互 UI | [charmbracelet/huh](https://github.com/charmbracelet/huh)（Charm 系，活跃） |
| 配置发现 | AI provider 解析 `~/.zshenv` / `~/.zshrc`；配置文件位于 `~/.siti/{network,tunnels,profiles}/*.yaml` |
| 测试 | 标准库 `testing` + golden 文件 snapshot |
| 发布 | [goreleaser](https://goreleaser.com/) — 交叉编译 + Formula 自动更新 |

## 开发流程

```bash
make help          # 列出所有命令
make build         # 构建到 ./siti
make test          # go test -race -count=1 ./...，可指定 PKG 和 RUN
make tidy          # go mod tidy -diff 和 go mod verify
make smoke         # 临时编译，检查版本、schema、内嵌说明和生成的命令目录
make check         # 与 CI 一致的完整检查
make release-check # 离线校验版本、变更记录和发布脚本
make snapshot      # 本地 GoReleaser 快照和校验和
make verify-release # 使用 gh 从 GitHub 复验最新正式版和 Homebrew 配方
go run . ai list   # 直接跑某个命令
```

源码改完直接 `go run .` 验证；不需要先构建。

## 版本发布流程

1. 修改 `version.go` 中的 `var version = "X.Y.Z"`
2. 更新 `CHANGELOG.md`，加一段 ISO 日期 + 版本号
3. 执行 `make check` 后推送到 `main` 分支

### 版本号升级规则（AI 助手必须遵守）

本项目是 main 分支即发版的一条流（trunk-based）流程：**每次提交都代表一次发版**。

#### 硬性规则

- **每次提交必须升级 patch 位（z）**：`2.0.9` → `2.0.10`，无例外。
- **AI 只允许升 z**：任何代码变更（bug 修复、重构、文档、测试）都直接 +1，不需要用户提醒或确认。
- **禁止升 minor / major**：除非用户明确说"升 minor"或"升 major"，否则 AI 不得触碰 x 和 y 位。

#### 提交流程

每次 `git commit` 时，AI 必须在同一批 staged 变更中包含：
1. `version.go` 中 z +1
2. `CHANGELOG.md` 中新增对应条目

提交完成后，在输出中追加一行 `→ 版本: vX.Y.Z`，方便用户确认。

#### CI 门禁

`publish-on-version-bump.yml` 会对比上一个 git tag 与新版本：
- 仅 patch 升级必须严格 +1，并有对应日期的 CHANGELOG 条目。构建、vet、测试、依赖检查和命令文档检查通过后才能发布。
- minor 升级：要求 commit message 含 `[minor-bump]`
- major 升级：要求 commit message 含 `[major-bump]`
- 不满足则发版任务失败，强制人工确认

GitHub Actions 自动：
- 从 `version.go` 提取版本 → 创建 `vX.Y.Z` tag → push
- goreleaser 用该 tag 交叉编译（darwin/linux × amd64/arm64）
- 上传 GitHub Release + checksums + 自动更新 `SeSiTing/homebrew-tap` 仓库的 `Formula/siti-cli.rb`

发布任务从 GitHub 下载四份归档并核验校验和、补全和当前平台的程序版本。只有验证通过才写入 tap，写入后回读远端文件。已有正式发布时，重跑复用归档。若只创建了标签，重跑主干任务或从 Actions 选择 "Release from Tag" 继续。旧版补发不会回退最新配方。

**所需 secrets**（仓库 Settings → Secrets and variables → Actions）：
- `HOMEBREW_TAP_TOKEN` 仅需对单独的 `SeSiTing/homebrew-tap` 仓库有 contents 写权限。当前源码仓库由 `GITHUB_TOKEN` 发布。
- `.github/release.py` 检查版本、提交和标签，校验四份归档后生成 Formula。手动补发旧版不会将 tap 回退到旧版。

## 架构

### Shell 环境变更使用 exit-10 协议

- `siti init` 生成的 wrapper 用 `mktemp` 创建私有空文件，传入 `SITI_EVAL_FILE` 和 `SITI_SHELL`。
- `cmd.Execute` 保存文件路径并从环境移除，避免子进程继承。`Eval(c, lines...)` 只排队受控语句，涉及持久写入时先调用 `prepareEval(c)`。
- `Execute` 完成后返回 10，只有文件非空且返回码为 10 时，wrapper 才会加载它。子进程直接返回 10 时保留原始退出状态。
- stdout 只承载业务输出，绝不作为 Shell 脚本执行。`os.Exit` 只出现于 `main.go`。失败时 wrapper 删除临时文件并保留错误码。
- `internal/shell` 为 Bash/Zsh 和 Fish 生成对应语句，变更时同步 golden 和真实 Shell 集成测试。

- `brew update` 只对明确的瞬时网络错误重试一次；证书、权限和 tap 信任错误不得重试
- 内置 `studio` tunnel preset 使用 SSH Host alias `mac-studio`，可被 `~/.siti/tunnels/studio.yaml` 同名覆盖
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
│   ├── ci.yml                    # PR 检查：build/vet/test/tidy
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
    "github.com/SeSiTing/siti-cli/internal/shell"
    "github.com/spf13/cobra"
)

var fooCmd = &cobra.Command{
    Use:   "foo",
    Short: "一行描述",
    Args:  cobra.NoArgs,
    RunE: func(c *cobra.Command, args []string) error {
        // 普通命令：直接 fmt.Println / printErr，return nil
        fmt.Println("结果")

        // 需要改父 shell 环境时：
        // Eval(c, shell.Export("FOO", "bar"))
        // return nil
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
- 提交前必跑 `make test && make tidy`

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

## 当前已知技术债

- Wi-Fi 系统写入、付费推理、真实发布与真实软件升级需要单独的受控验证。常规测试避免修改开发机和外部服务。
