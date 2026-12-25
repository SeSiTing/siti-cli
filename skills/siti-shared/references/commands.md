# siti 命令目录

由 siti commands --markdown 生成。影响列包含可选参数可能触发的操作。

| 命令 | 说明 | 影响 |
|---|---|---|
| `ai clear` | 清除客户端切换配置 | shell_write, local_write |
| `ai credential import` | 从环境变量导入 API Key 到系统凭证库 | local_write |
| `ai credential remove` | 从系统凭证库删除 API Key | local_write, destructive |
| `ai credential status` | 查看系统凭证状态（不显示密钥） | read |
| `ai current` | 显示各客户端当前 AI 配置 | read |
| `ai doctor` | 检查 AI 切换配置与凭证 | read |
| `ai health` | 检查 AI 配置，按需检测网络或协议 | network_read, remote_execution |
| `ai history` | 查看本 shell 的服务商记录及当前 Codex 配置的备份 | read |
| `ai list` | 列出所有可用的 AI 服务商 | read |
| `ai recommend` | 按客户端、凭证和 SITI_AI_PREFER 推荐本地可用配置 | read |
| `ai rollback` | 恢复上次切换的 shell 服务商，或显式回退 Codex 全局配置 | shell_write, local_write |
| `ai setup` | 初始化 Grok Build 的 siti 模型入口 | local_write |
| `ai switch` | 切换 AI 服务商 | shell_write, local_write |
| `ai test` | 匿名 HEAD 检查当前 Claude 端点，--live 才验证模型 | network_read, remote_execution |
| `ai usage` | 调用已安装的 ccusage 离线统计本地用量与估算费用 | read, local_execution |
| `auth browsers` | 检查 Chrome 扩展安装情况，生成 Skill 实时连接诊断请求 | local_probe, local_execution |
| `auth doctor` | 检查登录索引并汇总候选状态 | read |
| `auth list` | 列出登录目标及候选状态 | read |
| `auth login` | 选厂并交给 siti-login 复用会话或登录 | local_execution, remote_execution, local_write |
| `auth plan` | 生成浏览器登录计划，不访问网站 | read |
| `auth resolve` | 匹配唯一登录候选，不读取凭据 | read |
| `auth search` | 按工厂号前缀或名称查找已核验登录候选 | read |
| `auth status` | 通过 siti-login 检查当前浏览器的黑湖会话 | local_probe, local_execution |
| `brew up` | Homebrew 更新、升级、验证，可选清理 | network_read, local_execution, local_write, destructive |
| `commands` | 离线列出命令和可能影响 | read |
| `config check` | 离线校验 YAML、场景引用与环境变量冲突 | read |
| `config edit` | 用 VISUAL 或 EDITOR 编辑 YAML 草稿，通过校验后替换 | local_write |
| `doctor` | 默认离线诊断本机环境和 PATH，可选联网检查 GitHub | read, local_probe, network_read |
| `init` | 输出 shell wrapper 配置（添加到 shell 配置文件） | local_write |
| `ip` | 显示内网和公网 IP 地址 | read, network_read |
| `logs clean` | 递归预览并确认清理当前目录中的 *.log 文件 | local_write, destructive |
| `net apply` | 应用指定的固定网络配置 | system_write, local_write, network_read |
| `net check` | 检查网络连接状态（ping baidu/google/github） | read, network_read |
| `net diagnose` | 按 DNS、TCP、TLS、HTTPS 阶段比较直连和已配置代理 | read, network_read |
| `net diff` | 预览 Wi-Fi 变更 | read |
| `net list` | 列出可用的 network profile | read |
| `net reset` | 强制恢复 DHCP 和自动 DNS | system_write, local_write, network_read |
| `net status` | 查看当前 siti 管理的网络配置 | read |
| `passwords audit` | 扫描当前 Apple 密码列表并生成脱敏报告 | local_probe, local_write |
| `passwords title` | 预览搜索标题，不写入密码库 | read |
| `port free` | 检查端口是否可绑定 | read, local_probe |
| `port kill` | 先 TERM 并验证释放，支持 3000,8080 或 8000-8010 | local_execution, destructive |
| `port list` | 列出 TCP 监听进程和 Git 工作树 | read |
| `port next` | 查找起始端口或之后的可用端口 | read, local_probe |
| `port watch` | 每两秒查看监听状态（JSON 按行输出） | read |
| `port who` | 查询端口持有者 | read |
| `profile apply` | 默认预览，显式 --apply 后应用场景 | system_write, shell_write, local_write, network_read, local_execution |
| `profile current` | 显示当前 shell 最后应用的场景，使用 diff 核对实际配置 | read |
| `profile diff` | 预检并显示配置差异 | read |
| `profile list` | 列出本机场景 | read |
| `proxy git off` | 关闭持久的 Git 全局代理 | local_write |
| `proxy git on` | 持久开启 Git 全局代理 | local_write |
| `proxy off` | 当前终端关闭代理（适用于软路由） | shell_write |
| `proxy on` | 当前终端开启代理（Git/Homebrew/curl） | shell_write |
| `proxy status` | 查看当前代理状态 | read, local_probe |
| `run` | 仅为子命令选择 AI 和终端代理，保留其退出状态 | local_execution |
| `schema` | 离线查看指定命令的影响及参数 | read |
| `skills install` | 向指定目录安装轻量入口，保留自定义文件 | local_write |
| `skills list` | 列出内嵌 Skill | read |
| `skills read` | 读取内嵌操作规范 | read |
| `ssh` | 自动选路登录 Studio，或检查 SSH 连接速度 | network_read, local_execution, remote_execution |
| `status` | 汇总本机环境状态 | read, local_probe |
| `statusline` | 输出单行 Claude 和代理状态 | read |
| `tools clean-links` | 预览 PATH 失效软链接，显式 --apply 后移入备份 | local_write, destructive |
| `tools doctor` | 检查 PATH 冲突 | read |
| `tools list` | 读取已安装工具版本 | read, network_read |
| `tools which` | 查找生效路径和重复安装 | read |
| `tunnel check` | 检测 SSH master、本地监听和已配置的 HTTP 服务 | read, network_read |
| `tunnel down` | 关闭后台 SSH tunnel | local_write, network_read, local_execution |
| `tunnel list` | 列出可用的 tunnel profile | read |
| `tunnel status` | 查看 SSH tunnel 状态 | read, network_read |
| `tunnel up` | 后台启动 SSH tunnel，内置 studio 默认自动选路 | local_write, network_read, local_execution |
| `upgrade` | 升级自身、brew、npm 或原生工具 | network_read, local_execution, local_write, destructive |
| `version` | 显示本机版本，--check 优先通过 gh 查询 GitHub 正式版 | read, local_probe, network_read |
