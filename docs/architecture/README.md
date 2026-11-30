# 架构地图

本页是 owl 代码库的结构总览，给要在多个包之间改动的人（和 agent）用。各子系统的行为契约仍以
[docs/subsystems](../subsystems/README.md) 为准；这里只回答"一个概念归哪个包、谁可以依赖谁、
同类事情用哪一个标准实现"。治理进度与任务池见 [governance.md](governance.md)，决策记录见
[decisions/](decisions/)。

数据取自 2026-11-29 的 main（`fffe354ff`）：127 个包，非测试 Go 约 60 万行，测试约 77 万行；
前端 `internal/gui/assets`（`app.js` 约 1.25MB，另有约 60 个按需加载的脚本）。

## 分层

依赖只能从上往下（层号大的导入层号小的或同层的）。权威分层表是
[layers.txt](layers.txt)，由 `internal/testenv` 在每个包的测试运行里检查（见
[ADR 0003](decisions/0003-layer-table.md)）。新包必须先在表里声明自己的层。

| 层 | 名称 | 职责 | 代表包 |
| --- | --- | --- | --- |
| 0 | base | 不含 owl 领域知识的基础设施：文件、锁、路径、正则、进程、编辑别的应用的配置 | `steady` `edit` `appdir` `filelock` `lazyre` `redact` `retryafter` `sse` `pidexists` `testenv` |
| 1 | config | 设置、模型目录、平台服务（进程、代理、WSL、更新） | `settings` `catalog` `proc` `netproxy` `update` `wslrun` |
| 2 | runtime | 插件运行时与隐私脱敏 | `plugin` `pii` `masking` `mcpauth` |
| 3 | domain | provider、账号、会话、用量、权限、预算 | `provider` `access` `sessions` `usage` `budget` `middleware` |
| 4 | gateway | 网关服务器：路由、回退、协议转换、请求钩子 | `gateway` |
| 5 | integration | 把网关接进各个 agent、Library、MCP 服务、备份同步 | `agent` `library` `backup` `davsync` `imagemcp` |
| 6 | shell | 入口：GUI、CLI、TUI，内置插件 | `gui` `cli` `tui` `plugins/*` 根包 |

规模集中在四个包：`gateway`（14.1 万行）、`provider`（10.6 万行）、`agent`（7.1 万行）、
`gui`（4.3 万行 Go + 前端）。它们各自是一个"深模块"：对外接口相对窄，内部庞大。拆分它们
不是目标本身，只有当拆出的部分有独立的职责、调用方和测试时才拆（见 governance.md 的候选项）。

## 同类事情的标准实现

| 事情 | 标准实现 | 不要做 | 强制方式 |
| --- | --- | --- | --- |
| 整体替换 owl 自己的文件 | `steady.WriteFile` | 手写临时文件 + `os.Rename`；`os.WriteFile` 原地覆盖已有文件 | `internal/steady` 的 `TestNoHandRolledAtomicWrite`、`TestNoPlainWholeFileWrite`（[ADR 0002](decisions/0002-whole-file-writes.md)） |
| 判断路径 p 是否在目录 dir 里 | `pathwithin.Within`（realpath 调用方先自己解析双方，再传进来） | 手写 `filepath.Rel` 结果与 `".."` 比较；`strings.HasPrefix(x, dir+sep)` 前缀 | `internal/pathwithin` 的 `TestPathWithinHasOneCheck` |
| 修改别的应用的配置文件 | `edit.WriteAtomic` / `edit.WriteAtomicMode` | 直接 `os.WriteFile` 覆盖 | 同上 |
| 读别的进程可能正在替换的文件 | `steady.ReadFile` / `steady.Stat` | `os.ReadFile`（Windows 上会读到"拒绝访问"） | 评审 |
| 启动子进程 | `proc.Command` | `exec.Command` | `TestNoCommandBypassesProc` |
| 包级正则 | `lazyre.New` | 包级 `regexp.MustCompile` | testenv 逐包检查 |
| 指向文件夹的环境变量 | `appdir.Getenv` | `os.Getenv` | `TestFolderVarsReadThroughAppdir` |
| 显示路径时把 home 写成 `~` | `appdir.Tilde` | 各自 `"~" + p[len(home):]` | `TestHomeWrittenTildeThroughAppdir` |
| agent 的环境变量 | 登记在 `agentenv.Vars` | 散落的名字 | `TestFolderVarsAreListed` |
| 日志 | 标准库 `log`，由 `applog` 接到文件 | 自建日志器 | 评审 |
| 读 `Retry-After` 头 | `retryafter.Parse`（上限、钳零留在调用方） | 各自 `strconv`/`http.ParseTime` | `TestRetryAfterHasOneParser` |
| 切分 SSE 事件（边界、注释行、单行 JSON data） | `sse.CommentLines` / `EventEnd` / `SplitEvent` | 各包手写 `eventEnd` 等 | `TestNoHandWrittenEventSplitters` |
| 判断一个 pid 是否有进程 | `pidexists.Exists`（别的用户的进程算存在；Windows 上无权打开算不存在） | 各自 `syscall.Kill(pid, 0)` / `WaitForSingleObject(h, 0)` | `TestProcessExistenceHasOneCheck` |
| 按 `provider.StampNow` 缓存构建结果 | `provider.Cache[K,V]` | 各包自建 stamp+TTL map | 评审 |
| 按 mtime/size 缓存一个文件的解析结果 | `filememo.Read`（鉴权路径用 `ReadNow`）；失败保留上次好结果用 provider 的 `readKeepingGood` | 手写 stat+mtime 缓存 | 评审 |
| 测试换时区 | `testenv.Zone`（代码读 `localzone.Local()`） | 测试写 `time.Local` | testenv `globalSwapHere`、`localZoneHere`（[ADR 0005](decisions/0005-failed-read-and-test-hygiene.md)） |
| 解码 wsl.exe 的输出 | `proc.DecodeWSL` | 各自判断 UTF-16 | 评审 |
| 出站 HTTP 代理 | `netproxy.Transport` / `Dispatch` | 包级变量里读 `http.DefaultClient.Transport` | `TestNoHandBuiltTransport` |
| HTTP 网关路由的访问属性 | 注册时声明 `routeAccess`（只读、并发槽） | 事后在中间件里按路径猜 | 零值 panic；`TestKeySlotRoutesReachVendor` |
| 前端可见文字 | `t()` + `i18n.js` | 硬编码 | GUI 测试 `i18n-keys` |
| 前端下拉菜单 | `openProtoMenu` | 原生 `<select>` | 评审 |

## 状态的权威来源

| 状态 | 权威来源 | 读写入口 |
| --- | --- | --- |
| 用户设置 | `~/.config/owl/settings.json` | `internal/settings` |
| provider、key、账号 | `~/.config/owl/providers.json`、`logins.json` 等 | `internal/provider` |
| 插件列表与开关 | `plugins.yml` | `internal/plugin`、`internal/pluginrt` |
| 模型目录 | 内置快照 + 同步缓存 | `internal/catalog` |
| 会话 | 各 agent 自己的会话文件（只读）+ owl 的索引缓存 | `internal/sessions` |
| 用量与花费 | owl 缓存目录下的用量日志 | `internal/usage` |
| 网关运行时状态（粘性、休息中的账号） | 网关进程内存，落盘到缓存目录 | `internal/gateway` |
| 别的 agent 的配置 | 那个 agent 自己的文件 | `internal/agent` 经 `internal/edit` 写 |

## 已知的结构性耦合

- `agent`（第 5 层）导入整个 `gateway`（第 4 层）约 50 个符号，其中大半是"怎么连到网关"
  （`URL`、`Token`、`TokenFor`、`Port`）与模型知识（`Desktop*`、`Codex*`）。方向合法，但
  `agent` 的编译和测试因此依赖网关的 14 万行。候选治理见 governance.md。
- `library` 同样导入 `gateway`（MCP hub 的名字与常量）和 `agent`。
