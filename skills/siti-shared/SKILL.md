---
name: siti-shared
description: 与当前 siti 二进制配套的本地诊断、预览和执行规范，由 siti 入口按需读取。
---

从离线的 `siti doctor --json` 开始。只关注某个领域时加 `--path`、`--network`、`--ai`、`--tools` 或 `--tunnel`。用 `siti doctor --github` 联网核实 gh 登录态和 REST API 额度。报告中 warning 表示需要核对，使用 `--strict` 可让警告也返回失败。

用 `siti skills read siti-shared references/<文件名>.md` 读取所需说明。

- `network` 介绍链路和 Wi-Fi 诊断。`proxy` 和 `tunnel` 分别介绍代理范围与 Studio SSH 选路和转发验证。
- `profile` 介绍工作场景和进程隔离。`troubleshooting` 介绍 Shell、错误码和跨机报告比较。
- `ai` 涵盖模型检测、按命令隔离及全局配置。
- `tools` 涵盖 GitHub 版本查询、升级、重复安装和 PATH 失效软链接清理。先用 `siti tools clean-links` 预览。
- `commands` 提供随本版生成的命令与影响列表。

Agent 发起的子 Shell 无法修改用户正在使用的终端。单次操作优先使用 `siti run`。不要代替用户在 Agent 的临时 Shell 中切换后声称用户终端已经生效。

V3 非生产环境在临时个人设置页打开头像 → 切换账号，仅读取「当前账号」紧邻卡片，禁止点击切换按钮。账号与个人设置一致、工厂号唯一时才返回 tenant 和 evidence=current-account。identity-matched 表示页面工厂号与台账角色均匹配，identity-conflict 停止换号。无证据时不能将 candidates 当作页面工厂号。

用 `siti auth login` 打开选厂列表，按 / 搜索、方向键选择、回车确认。也可用 `siti auth login 694 --env feat --role ZMG`。最近选择只在交互时按产品保存环境、工厂号和角色到 ~/.siti/auth/recent-产品.json，不代表已登录。默认内置，--profile 999、666 或 9909 指定 Chrome。用 `siti auth status` 检查选定资料已有的 V3 页面，非生产必要时打开临时个人设置页核实账号。用 `siti auth browsers` 查 macOS 的 ChatGPT 扩展安装情况，--live 核对实时连接。终端 login、status 和 browsers --live 启动交互式 Codex，需要可用的 Codex CLI、Skill 和浏览器服务，可能产生模型用量。新会话无法保证访问原会话的内置标签。--json 只输出本机请求供当前 Skill 执行，不启动模型、不代表执行结果。

工厂快捷选择用 `siti auth search 694 --env feat --json` 或 `siti auth search "工厂名片段" --json`。按工厂号前缀或名称片段匹配，可用 --product 指定产品。只列可用候选。多项时让用户选择环境、完整工厂号及角色，唯一且符合任务时用完整值生成 auth plan 并核对当前会话。无匹配不猜测，生产审批不变。

黑湖登录先用 `siti auth doctor v3 --json` 查看汇总，再用 `siti auth resolve <product> <env> <tenant> --role <alias> --json` 定位候选。仅将目标交给 blacklake-login。不得读取或输出密码，候选不能代替生产审批、身份验证和业务页复验。

浏览器登录使用 siti-login，先运行 siti auth plan --help。密码盘点使用 siti passwords audit --html 新文件，仅生成本机报告。不要将原始密码、账号或报告提交仓库。

先由 siti-login 核对浏览器资料，再用 blacklake-login 核对业务身份。指定 Chrome 时默认 999，--profile 666 使用独立资料。不得静默换号或新开无痕。
