# 架构治理：进度与任务池

本文件是架构降熵工作的唯一进度来源（上下文压缩后以此恢复）。结构总览见
[README.md](README.md)，决策见 [decisions/](decisions/)。

## 做法

每一批是一个闭环：扫描 → 列真实调用方 → 比较方案选总复杂度最低的 → 迁移全部调用方 →
删除被替代的实现 → 独立复审 → 验证 → 加防回归守卫 → 在此记录。一批一个 commit（或一组相邻
commit），不留新旧两套并存。需要产品决策、破坏性迁移或重大架构变更的，记到「待确认」，不动手。

判断一层抽象是否保留用 Deletion Test：删掉它，复杂度是消失还是摊到调用方？只有后者才保留。
语义不同的东西不为形式统一而合并（例如 `samePath` 有"跟随符号链接""大小写不敏感""纯字面"
三种语义，各有理由）。

## 进度

| 批次 | 内容 | 状态 | 证据 |
| --- | --- | --- | --- |
| 0 | 架构地图、分层、标准实现表、任务池 | 完成 | 本目录 |
| 1 | 整体替换文件归一到 `steady.WriteFile`（44 个函数），AST 守卫 `TestNoHandRolledAtomicWrite`，白名单 26 条带理由 | 完成 | ADR 0002；`843a23973` `ad210f5cd`；20 个被改包整包测试全绿（gateway 1144s）；守卫红/绿复核 |
| 2 | 依赖分层表 `layers.txt`（127 包 7 层，三种 GOOS 下与 `go list` 一致）+ testenv 逐包检查（≈0.35ms/包）+ `TestLayersHold` | 完成 | ADR 0003；与批次 1/4/6 新增的导入合并后仍全绿；上行导入探针复核为红 |
| 3 | otel 未定义 `toast` 修复（用户填错 OTLP headers 或清空 Langfuse 地址时页面抛 ReferenceError、无提示）；96 处内联报错归一到 `statusErr`/`statusTErr`，守卫 `statuserr_test.go`；app.js 代码 −168B | 完成 | 新 GUI 测试旧代码 22/38 红、修后 38/38 绿（双引擎 × 五语言）；14 个 GUI 文件 305/307，2 红为 `mobile-web` Chromium zh 计时（单跑 30/30），见「已知」；`internal/gui` 整包绿 |
| 4 | 文件夹类环境变量归一到 `appdir.Getenv`/`appdir.Home`（约 30 处，proc、agent、update、library、netproxy、plugin、daemon、gateway、gui、cli）；守卫 `TestFolderVarsReadThroughAppdir`，白名单只留缓存键（`settings.pathNow`） | 完成 | 4 个行为变化点（相对 XDG_CONFIG_HOME/PASEO_HOME/CLAUDE_CODE_TMPDIR/HOME 不再落到工作目录）各有旧代码上红的测试；13 个被改包整包绿（gateway 930s）；Windows 仅编译验证 |
| 5 | 前端未定义全局变量静态守卫 `TestAssetsReferenceNoUndefinedGlobal`（moejs 作用域解析 73 个脚本，0.15s，CI 可跑）；浏览器全局白名单 80 个，防腐烂 | 完成 | 初扫只发现 `toast` 一个真 bug（批次 3 修）；`internal/gui` 整包 167s 绿；注入未定义调用复核为红 |
| 6 | `proc.Detach` 取代 4 包 7 份 `detach`（6 个调用点，删 4 个文件）；5 份 `contains` → `slices.Contains`（74 处调用） | 完成 | 9 个被改包整包测试全绿（agent 241s、provider 174s）；Windows 常量数值逐一核对（仅编译验证） |
| 7 | 每个有测试的包都经 `testenv`：37 个包新增 TestMain，`agentenv` 用外部测试包避环；`testenv.CheckHere` 集中逐包检查，gateway、claudetui、peeruid 等自隔离入口在 `m.Run()` 后调用；守卫 `TestEveryTestedPackageGoesThroughTestenv`（白名单为空） | 完成 | 39 个改动包整包绿（gateway 862s、claudetui 182s）；测试函数体零改动；新包无 TestMain 的探针复核为红 |
| 8 | 设置保存 `settingsapi.Merge` 改为以 `Keys` 为唯一来源的白名单合并：332 → 86 行，删约 150 行逐字段手抄；页面没发的 Keys 字段保持原值（以前清零），显式 null 仍恢复默认 | 完成 | 9 个特征基线由旧代码生成、新代码逐字节通过；3 个新测试旧代码红；14 个设置相关 GUI 文件 272/272；便携沙箱 `owl settings set` 前后非页面字段不变；我注入「清零 Port」复核为红 |
| 9 | 网关路由的只读 key 许可与 key 并发槽改为在注册处声明（`readOnlyRoute`/`noKeySlot`/`eagerKeySlot`/`lazyKeySlot`，槽位零值注册时 panic），删除 `readOnlyRoutes`/`keySlotRoutes` 与两个测试清单；新增路由从改 5 处变为 1 处 | 完成 | 122 条路由迁移前后逐条相等（24 只读、40 占槽）；gateway 整包 858s、`-race` 子集绿；合入后守卫 14 项绿 |
| 10 | 按字节截断会切断 UTF-8 的 `clip` 两处（oidc 错误/日志、gateway 里 Claude Code 回复的报错）改为退到字符起点；其余 8 个截断函数核对均已按字符 | 完成 | `da6056516`；两个新测试旧代码红（`\xe7\xad…`） |
| 11 | 测试里的 agent 豁免清单收进 `agent.Agent` 声明：`noLibrary` 42 项 → `NoLibrary`、`genericIcon` 7 项 → `GenericIcon`；守卫改读 `agent.All()`/`Clients()`。无 Library 目标且用通用图标的新 agent 从改 3 处变为 1 处 | 完成 | 前后集合逐项相等（42/7）；我对 agent 非测试改动做规范化增删比对，仅新增字段与赋值；agent 239s、library 161s、gui 177s、sessions 71s 整包绿 |
| 12 | 跨包钩子接线归一：盘点 init 内 57 处、入口显式 43 处；依赖方向使"全部入口接线"不可行，标准方式定为**供应方包的 `init()` 注册**（同 `database/sql` 驱动），入口只留运行期/构建期值（18 处白名单带理由）；`cli.run()` 里 9 个纯钩子迁到 agent 的 init；守卫 `wiringHere`（逐包，经 `CheckHere`）+ 根包 `TestWiringIsInInitOrListed` + `TestLowerPackageHooksAreWired` | 完成 | 7 个包整包绿（gateway 906s、agent 262s）；沙箱 `owl library` 真实运行；我在 fx 注入非 init 跨包赋值复核为红 |
| 13 | 网关并发槽声明的行为校验 `TestKeySlotRoutesReachVendor`：经真实服务栈逐条发最小请求到假厂商，到达上游却 `noKeySlot` 即失败（122 条：49 条实发、39 条到达、51 条按 `slotExempt` 跳过、22 条写理由未发）。顺带修复：`:countTokens` 后缀豁免让 native 子树的请求绕过 key 并发上限，改为按路由判定（独立 commit） | 完成 | `7ee91efe5` 修复（旧规则下新测试红）、`397872080` 行为测试；当前无错误声明；gateway 整包 861s、`-race -count=3` 绿；我把 embeddings 改为 `noKeySlot` 复核为红 |
| 14 | 出站请求传输层：Devin 图片请求不走账号代理（仍可触达：插件模型列表整形用它，已修）；ChatGPT 登录/模型列表不进请求日志（已修）；7 份「克隆→Func→Dispatch」配方归一为 `netproxy.Transport`，守卫 `TestNoHandBuiltTransport`（白名单 5 条，均为有意不走代理或防 SSRF） | 完成 | A、B 各有旧代码红的测试；9 包整包绿（gateway 916s、agent 271s，provider 首跑一红见「已知」，单独整包重跑 148s 绿）；我在 fx 注入手建 transport 复核为红 |
| 15 | `sessions` 改写 Codex rollout：`rewriteHead`（整块）迁到 `edit.WriteAtomic`，修掉不 fsync、把符号链接换成普通文件、拆硬链接、同内容也重写；两个流式写者（可达数十 MB、可带 zstd）保持流式，但改为经 `edit.Target` 写链接目标；白名单理由精确化 | 完成 | 5 个新测试旧代码红；sessions 53s、edit、steady 整包绿；我把 `rewriteHead` 换回旧实现复核 3 项红 |
| 16 | `mobile-web` GUI 测试偶发红：根因是测试用 Node 时钟的固定 350ms 停顿代替页面状态——"阅读者滚动窗口"从浏览器派发 scroll 事件起算，负载下事件晚到时窗口未关，450 不被回滚。产品无竞态；测试改为等页面状态（rAF 上等回到目标值、等 `purposeUntil` 过期、等 1 秒 put-back 窗口过去） | 完成 | 注入延迟旧断言 6/6 红；修后去注入 10/10 全绿（双引擎、中英）、保留注入 3/3 绿 |
| 17 | 缓存归一：Codex prompt 文件的手写缓存把失败读取缓存成空 → 改走 `filememo` + `readKeepingGood`（失败保留上次好结果）；写入端 `saveCodexPrompts` 原地 `os.WriteFile`（半写的根因）→ `steady.WriteFile`；gateway `stamped` 与 agent `stampedLists` 合并为 `provider.Cache[K,V]`（10 个调用点，删两套实现） | 完成 | `bd49c7466` 旧代码红（`TestCodexPromptFileHalfWrittenThenFixed`）；provider 181s、agent 254s、gateway 881s 整包 ok；`TestCache*` -race -count=10 ok；我复核迁移等价（旧 gateway"建时 stamp 变则不存"→新存于旧 stamp 下不会命中）；`102819a74` 写入端 |
| 18 | testenv 替身首次运行无上限等待：第三次整合全量里 `internal/routes`（批次 7 起走 testenv）测试已 PASS，`RemovePrograms` 却等了 49 分钟，9 个 `#!/bin/sh exit 1` 替身卡在 `_dyld_start`（macOS 首次运行检查未放行），包在 45m 超时处死、9 个进程成孤儿。`RemovePrograms` 与 `Zone` 改为 `settleWarming(30s)`：超时杀掉并在 stderr 点名，被杀的不记为已运行 | 完成 | `TestStuckFirstRunIsKilled` 注入永不退出的首次运行；去掉 Kill 后红（`settleWarming still waits…`），恢复后绿 |
| 19 | 安全状态文件：access/mtls 读改 `steady.ReadFile`/`steady.Stat`；`caller-keys.json` 写改 `steady.WriteFile(…, 0o600)`（删 OpenFile/Chmod/edit 三步）；不引入 `lastgood`（`.bak` 是写入前一代，撤销后写坏会让已撤销 key 复活）。取舍：单独链接的 caller-keys.json 写后变普通文件，同 ADR 0002 对 owl 自有状态的决定 | 完成 | 4 处手动注入各红（坏文件当空→"reported as saved"；回退 .bak→"revoked key came back"，access 与 mtls 各二）；access/mtls/steady ok、gateway 923s ok、cli 54s、gui 171s ok；windows vet 0、linux `-tags nogui` vet 0；**漏**：丢掉了"只读存储拒绝写"的第一步，批次 19 未跑 backup，第四次整合全量红（backup `readonly-store`），`0a78aebd0` 恢复并在 access 自己的测试里守住 |
| 20 | 原地整写审计：非测试代码 108 个 `os.WriteFile`——39 处 owl 状态/缓存/备份 → `steady.WriteFile`；5 处别的应用配置 → `edit.WriteAtomic`/`WriteAtomicMode`（Claude Desktop profile、OpenHanako catalog 含密钥用 0600）；63 处保留并逐条写理由（新文件、刚建目录、只被 Stat 的标记、测试辅助）；守卫 `TestNoPlainWholeFileWrite`（`plainWrites` 52 个"包.函数"键，失效条目也失败） | 完成 | `51063dae9`…`35033b5ad`（文档提交未合，由主会话记录）；shortcut 新测试旧代码红；守卫探针红/绿；17 小包 + agent 310s、library 232s、provider 223s、gateway 985s、gui 202s、cli 86s、根包整包绿；合并后 steady 守卫在整合树上绿；我核对 edit 新文件默认 0644 与原写法一致 |
| 21 | 鉴权路径剩余：`readJoin`、`loadGroups`、`mtls.ca()`/`HasCA` 读改 steady；`account-groups.json` 写改 `steady.WriteFile(…,0o600)`（原 edit，新文件 0644→0600）；`access.ownSecrets` 与 `mtls.cachedClients` 两个手写缓存改 `filememo.ReadNow`（删 `own`、`cache`、`saves` 代数），修掉同 tick 同大小重写后已撤销值仍被认的缺口 | 完成 | 新测试旧代码红（`a value taken away is still named`、`a revoked certificate: <nil>`、groups 0644）；去掉 filememo 字节比较注入再红；access/mtls/steady/filememo ok、gateway 915s、cli 54s、gui 171s、根包 ok；access/mtls `-race -count=3` ok；windows vet、linux nogui vet 0 |
| 22 | Retry-After 解析归一：7 份手写（davsync dav/s3/github、gateway routing/cap/search_keys、otlp、provider、ghtoken）→ 第 0 层 `retryafter.Parse`（RFC 9110：非负浮点秒或 HTTP-date；NaN/Inf 拒绝；超大秒数饱和），上限与钳零留在调用方；修 otlp 日期形式不封顶、provider 与 ghtoken 不认日期、旧 `capRetryAfter` 超大值溢出为负；守卫 `TestRetryAfterHasOneParser`（白名单 3 条，均为同函数解析 X-RateLimit-Reset） | 完成 | `f33dc00b2`、`9b366855c`；三缺陷各一测试注入旧行为红；守卫探针红/绿；gateway 919s、provider 191s、davsync 81s、cli、gui、根包、testenv 整包绿；三平台 vet 0；合入后 retryafter/otlp/ghtoken/根包/testenv 复跑绿 |
| 23 | 跨包完全相同副本（AST 按函数体哈希扫描）：① "home 写成 ~" 7 份 → `appdir.Tilde`（改以 `Home` 为准、在分隔符处截止，修 `/Users/xy` 显示成 `~y`、相对 HOME 也缩写），守卫 `TestHomeWrittenTildeThroughAppdir`（白名单仅 piext 的远端 home）；② cli `closeMatches`+`editDistance` 是 `suggest.Close` 的逐行副本且只剩测试调用 → 删；③ WSL 输出解码 3 份 + `agent.parseDistros`（`wslrun.Distros` 副本）→ `proc.DecodeWSL`，修首字非 ASCII 的无 BOM UTF-16LE 被当 UTF-8 | 完成 | `b8cba98e7`、`d000eadc3`、`2f36cd7a2`；Tilde 两测试与 `TestDistros` 旧代码红（`~y/a`；`["KmՋ" …]`）；守卫探针红/绿；appdir、tui、update、cli、suggest、wslrun、proc 整包绿，agent WSL 子集 119 ok；三平台 vet 0 |
| 24 | SSE 事件切分归一：redact 与 middleware 逐字相同的 `commentLines`/`eventEnd`/`splitEvent` 与 gateway 的 `eventEnd`（8 个调用点）→ 第 0 层 `internal/sse`；Reader 系解析器（`readSSE`、`library.sseEvents`、search_glm、mcp_key、sniff、sseTap）在多行 data、EOF 末事件、注释存活信号上语义不同，保留并写明；修 `data:` 后多于一个空白的 JSON 被 middleware 钩子漏掉；守卫 `TestNoHandWrittenEventSplitters` | 完成 | `724a4f150` 基线（旧树绿）…`df7b03a47`；缺陷测试旧代码红（middleware 2、sse 2）；50,000 条随机串差分一致（共享版只多认合法的 `\n\r\n`）；redact 4s、middleware 1s、gateway 918s、library 141s 整包绿；redact/middleware -race 绿；守卫两种探针红；三平台 vet 0；合入后 sse/redact/middleware/retryafter/根包/testenv 复跑绿 |
| 25 | 跨进程镜像文件"先记 mtime 再读"：provider `readRetired`、gateway `stickOf`、native_compaction `checkpointFor`、claude_persist `loadShelf`（grep 新发现）读或解析失败后同一 mtime 永不重读 → 成功后才记、读走 `steady.ReadFile`、失败按路径 1s 限频重试（`retiredLook` 原节流只在读成功过时生效） | 完成 | `d115f5e0a`、`5dfbea21b`；4 个测试把顺序改回即红（"never read again"）；provider 161s、gateway 923s 整包绿；gateway 整包 -race 1658s 绿；取舍：`stickOf` 在 sticks 锁内，Windows 上 steady 遇共享冲突会等待（只在对方 rename 的毫秒窗口），接受；同类未改：desktop `loadPicked`、science、plugin_icon、codex_resume 失败后缓存到路径变更（无 mtime 门控，另一机制）→ P40 |
| 26 | 读失败缓存到路径变更：gateway `loadPicked`（Desktop）、science、`codex_resume`，provider `loadPlugIcons`、`lastQuotas.load`，library `cachedAbout`，pii `loadCache` 共 7 处 → 成功才记已读、读走 steady、ENOENT 视为尚无内容、失败按路径 1s 限频重试 | 完成 | `4cd363101`…`1d74e4503`；7 个测试改回旧顺序即红；gateway 917s、provider 166s、library 153s、pii 22s 整包绿；gateway 整包 -race 1670s 绿；三平台 vet 0；同类未改并写明理由（wsl 会话派生缓存自愈、gui 上次状态、cli_identity 会重问）；安全相关两处 → P42 |
| 27 | provider `-race` 三处 DATA RACE（main 单跑也红）：① plugin_checkin 测试改 `time.Local` 而被测代码根本不读它 → 删赋值；② `catalog.Changed`/`Forget` 包级函数变量被测试写、被插件协程读 → `atomic.Pointer` + `SetChanged`/`SetForget`（返回 restore），迁 123 处；③ 测试替换 `http.DefaultClient.Transport` → provider TestMain 装一次 `testRoute`（原子切换假服务器、仍包 probelog），迁 41 处；守卫 `globalSwapHere`（testenv 逐包检查：测试不得写 `time.Local`、`http.DefaultClient.Transport`，白名单 12 条）；顺带 catalog `TestListedByReadsAnIndex` 在 -race 下的分配界限按 `raceOn` 放宽（base 上实测 50224B） | 完成 | `e817975f4`、`e4c394d16`；provider 203s、catalog 6s `-race` 零竞争；三测试 -race -count=3 绿；provider、catalog、plugin、probelog、gateway 956s、agent、cli、profile、settings、testenv 整包绿；`go test -run ^$ ./...` 108 包逐包检查绿；守卫探针红；我改掉了编造的 issue 号 `#M27`；缺口：批次 12 的 wiring 守卫只看赋值，`SetChanged` 调用对它不可见（cli 是组合根，风险低） |
| 28 | 安全路径读失败须拒绝：① 共享读取器加 `readLoginsKnown`（文件在但自身与 .bak 都读不出 → unknown），`revokedLoad` 未知时不置 loaded、1s 限频重试，未知期间 `RevokedSignIn` 拒发（401，说明原因）、`SignInMarked` 视为已标记；只在本进程从未成功读过 logins.json 时出现；② netproxy `clientTLS` 由 `sync.Once` 改为锁 + 只缓存成功，失败下次握手重试，仍不退化为无证书发送 | 完成 | `629ef92fb`、`09feb43a5`；两测试改回旧代码红；provider 157s、netproxy 11s、gateway 915s 整包绿；三者 -race 绿（gateway 1671s）；逐包检查绿；三平台 vet 0；providers-accounts.md 补失败语义；用户可见变化（未知期拒发）按"失败关闭"标准采纳 |
| 29 | 全仓库 -race 既有红（main 上同样红）：新叶子包 `localzone`（`atomic.Pointer[time.Location]`），`testenv.Zone` 不再写 `time.Local`（#4360 根治），sessions/cli 的日期按 `localzone.Local()` 切；cli 信号处理的保存与等待加锁、测试计数原子化；agent Codex 重试与 WSL 测试在起协程前取值；sessions 测试不原地改已发布的缓存 state；gui `urgentBetween` 传入版本、health handler 只关一次；-race 下分配界限按 `raceOn` 实测放宽（非 race 不变）；守卫 `localZoneHere`（生产代码不得调用 `SetLocal`） | 完成 | `f774f7b16`…`494ce1d63`；修前基线 13 处 DATA RACE；修后两次 agent/cli/gui/sessions/provider -race 全绿零竞争；非 race 整包绿；`-run ^$ ./...` 108 包绿；生产代码真竞争：无（全为测试替换包级值）；`fb843a403` 把 gateway 的 `memoryZone`（同一概念的第二份）并入 localzone，TZ=UTC 下改回即红 |
| 31 | P41：读不懂就当空的四个写者（library `about.json`、pii 缓存、provider 插件图标缓存与 `quotas.json`）覆盖前先 `lastgood.KeepUnparsed`（与另 22 个调用方一致；解析不了的旧文件存为 `.bad-<time>`，读错误则不写）；`b0bfd9355` | 完成 | 4 个新测试，逐处把调用换成返回 nil 的桩后各自变红；`.`、library、pii、provider 整包绿；gofmt 空；darwin、windows、linux(`-tags nogui`) vet 均 0。未做：全仓库同类写者的再扫描 |
| 32 | 批次 31 的全仓库扫描：另 26 个"读不懂即当空、再整体写回"的 owl 自有状态写者补 `lastgood.KeepUnparsed`（provider 11 处、gateway affinity/compactions/rests、usage 5 处缓存、library mcp-hub-cards/bili、sessions cc-families、gui plugin-likes、maskrec checked、plugin bun state、cli quota-refresh）；排除清单（读失败即返回、写入与旧内容无关、别的应用配置、已有 .bak）逐项写理由；`56b18ef9e` | 完成 | 26 个 `Test*KeepsUnparsedFile`，把 KeepUnparsed 换成桩后全部变红；改动包整包绿（gateway 913s、provider 158s、plugin 171s、gui 182s…）；三平台 vet 0。热路径核对：`SawClient`、partner 计数等本来就先读同一文件、只在变化时写，多一次小文件读远小于既有 fsync。未写 AST 守卫：读者与写者跨函数、经路径 helper 相连，语法匹配误报多到只能靠白名单 |
| 33 | P45：usage 包与 usageapi、gui 的 Context/会话统计改读 `localzone.Local()`，缓存键不再依赖 `time.Local` 的指针身份；`zoneNamed` 的名字缓存以（名字, 本机时区）为键；两个 usage 测试改用 `testenv.Zone`，globalSwap 白名单删掉两条。gui `quota_alert` 保留 `time.Local`（只格式化厂商重置时刻，与 `provider.ResetClock` 同源，不参与按天切分）；`47ff7d321` | 完成 | 新 `zone_cache_test.go`：把 summary 缓存键改成常量、把 `Filter.loc()` 改回 `time.Local`，都会变红；usage、usageapi、gui、testenv 和根包在 TZ=UTC 与 Asia/Shanghai 下整包绿，usage 与 gui 的 -race 也绿 |
| 34 | P9：行菜单与应用菜单合成一个菜单槽位：`openRowMenu` 经 `holdMenu` 登记（Tab/方向键作为 `own` 传入），删除 `agentMenu`/`closeAgentMenu`，app.js 与 4 个插件的 23 处 `closeAgentMenu` 归零，连续两次关闭合并；Escape 回焦点统一带 `NO_SCROLL`；app.js −963B；`d917daa47` | 完成 | 新 `one-menu.test.cjs` 在基线两引擎都红（两个菜单同时打开：2 !== 1）、新代码 10/0，去掉 `openRowMenu` 首行的关闭后变红；35 个菜单相关 GUI 文件与基线逐个对照，没有新增红（menu-scroll 两边都是 18/6，issue #32）；gui、cli 整包绿 |
| 35 | P43：测试对包级状态的写入与还原。B 类：provider 的余额、Codex 版本、Copilot WSL 缓存在测试里不持锁就写（生产代码持锁读），12 个文件改为持同一把锁，codex 两处改用现成的 `ForgetCodexClientsForTest`；A 类：provider `servedAt`、library `npxSynced`/`npxInstall` 的清理改为还原原值。守卫 `cleanupZeroHere`（testenv 逐包检查）：清理里把"包初始化为非零"的包级值写成字面 nil 或零值，就失败；白名单为空，白名单里的条目在代码中不存在时也会失败；`04e11a111`、`55d08c51b`、`0c2c1d82a` | 完成 | 新 `TestBalanceCacheWritesHoldItsLock` 在旧代码上 -race 红；守卫手动破坏：把 gateway 清理改回 `sticks.m = nil`，`go test -run NoSuchTest ./internal/gateway` 失败，并指出 `keepunparsed_sweep_test.go:60 sticks.m`；provider、library 整包普通与 -race 绿，sessions、usage -race 绿。局限：清理里调用辅助函数、由辅助函数间接置 nil 的情况，守卫追踪不到 |
| 36 | "读失败即未知"这一类有了机器检查：`lastgood` 的 `TestNoSilentStateParse` 用 AST 找"同一函数读文件后丢弃 `json.Unmarshal` 错误"的写法，每一处要写进带理由的白名单，白名单条目在代码中不存在时也失败。现有 42 处逐一核对了写入端：25 处写入端已有 `KeepUnparsed`，9 处是派生缓存，7 处是别的应用的文件，1 处读的是同一函数刚写的清单；没有发现批次 32 漏掉的；`0485404f7` | 完成 | 手动破坏：加一个丢弃错误的探针读取、删掉一条白名单、把一条白名单改成不存在的函数，三种情况守卫都失败；恢复后通过 |
| 37 | 全仓库同构函数扫描（规范化函数体 AST，长度≥15 行，5999 个非测试函数，17 簇）：13 簇合并（cli 两个 dump 命令、provider 两个模型整数设置、4 个模型引用 setter、两个镜像排序、两个余额读取、library 项目条目分配与热门缓存、gateway 的 heic/webp 两对与 args 修正/分区、agent 的两个 map 读取与两个 unwire），4 簇保留（三种语言翻译、两种图片尺寸映射、usage 两种元素类型、跨包版本比较）；净 −132 行，导出签名与错误文案不变；`31e89597a`…`4f2efbd14` | 完成 | 改动包整包绿（gateway 918s、agent 235s、provider 155s、library 133s、cli 56s）；根包守卫、三平台 vet、gofmt 均过 |
| 38 | P8：路由页、插件页、Library（RTK 节省与市场安装数）、上下文页的 5 处计数改用标准的 `fmtN`，遵从用户的"中文单位"设置（以前这 5 处无视它，k/K 也不统一）；`ctxShort`（模型上下文窗口规格）按惯例保留 K/M。验收时发现子 agent 去掉了上下文页的取整与归零防护（按比例算出的部分会显示 512.333），主会话补回 `tokensN` 并加测试；`a0b3f9808`、`7d41e5be5` | 完成 | 新 `units-pages.test.cjs` 在旧代码上红（`123.0k` ≠ `12.3 万`）；去掉防护后 `ctxFmt` 输出 `512.333/undefined/-3`、恢复后 `512/0/0`；13 个相关 GUI 文件双引擎 206/206，与基线对照无新增红；gui 整包 184s、cli 57s 绿；核心脚本 −416 字节 |
| 39 | 文件名的唯一来源：对配置文件名字面量做跨包重复扫描，20 个文件名出现在不止一个包里。其中两个确实是同一个 owl 文件：`stash.json`（agent 写、provider 导入时读）收成 `provider.StashPath`，Codex 文件夹里的模型目录 `owl-models.json`（agent 写 3 处、provider 导入时据此跳过）收成 `appdir.CodexCatalog`；删掉 agent 里只做转发的 `stashPath`。其余同名文件都是别的应用的（Claude Code、Codex、Copilot CLI、Command Code、Cline 的 settings.json、config.toml、auth.json、providers.json），判为不合并；`appdir.hasFiles` 和 `gui.usedBefore` 列 owl 的文件名是为了回答不同的问题，而 appdir 在第 0 层，取不到 provider 的路径函数，保留。另外 `TestNoSilentStateParse` 扩展到 yaml 和 toml 的 Unmarshal；`dd8e94044` | 完成 | agent 292s、provider 192s、cli 113s、appdir、lastgood、根包整包绿；三平台 vet 0；删掉新增的白名单条目（omp）守卫就红 |
| 40 | 重试判定的唯一来源（用户报告：Claude Code 经公司 Copilot 中转用 Gemini 4 Argon，只看到 "Request timed out"）。根因在上游：模型这一轮以 `finish_reason:"error"` 结束，中转把这一帧包在 502 里返回。owl 的问题是"再问多少次都会一样失败"的判断在 `passing()` 和 `busy()` 里各写了一份，而且已经不一致，所以同一个请求对唯一的候选整轮重发了最多 15 次（每次约 100s，每次都发 216K token），真实错误被盖成了客户端超时。改为 `sameAskKindOf` 一份清单（askNever、askRetries、askOnceMore、askBusy），两处都读它；补上 `finish_reason` 错误帧（按 JSON 识别，也认中转包在 5xx 里的）和空回复：最多原地再问一次，不进 patience。顺带发现空回复在单提供方上会被问 14 次。同类问题移植了上游 3 个修复：`70039cd10`（两个账户都是 EOF 不算拒绝请求）、`ffaf9edf8`（GitHub 服务条款 403 是账户受限、不是登出，也不当忙碌重发；它的条件并进了这份唯一清单）、`0c9492f75`（WorkBuddy 400 11133 交给下一个成员，谁也不休息）；`ddd54b815`、`5cf47b337`、`607b5653f`、`6e6582e4a` | 完成 | 新测试在旧代码上红：错误帧 15 次（修后 2 次）、组内成员被休息、空回复 14 次（修后 2 次）；把 `frameFailed` 放宽成子串匹配后，两个反例变红；普通 502 仍是 15 次，不变。三个移植各自的测试拿掉生产代码都变红（GUI 的 routing-copilot-tos 0/10）。整合后 gateway、provider 整包和守卫的结果见下面的整合验证表 |
| 41 | "进程 pid 是否存在"收成一份：第 0 层新叶子包 `internal/pidexists.Exists`——unix 上 `kill(pid, 0)` 的 nil 或 EPERM 都算存在（含别的用户的进程），windows 上 `OpenProcess(SYNCHRONIZE)` 加 `WaitForSingleObject(h, 0)` 等超时即为在、无权打开读作不存在——取代 codexrelay、handoff、dirent、gui 的 4 份。`internal/update` 的 unix `alive` 语义不同（等的是 owl 自己的旧进程，EPERM 当已结束，父进程 pid 恒在），保留并写明理由；它的 windows 版改为调用标准实现。守卫 `TestProcessExistenceHasOneCheck` 用 AST 扫 `internal`、`build`、`plugins` 与根包的非测试代码，白名单只有 `internal/update/proc_unix.go:alive` 一条，条目失效也失败 | 完成 | 新包 4 项测试；守卫三种手动破坏（未登记探针、删白名单、白名单改成不存在的名字）均红；被改 6 包整包 293 项绿；windows 与 linux（`-tags nogui`）全量 vet 0；gofmt 空；全量见下面的整合验证表 |
| 42 | P12 复核：前端未定义全局守卫已由批次 5 建成（`TestAssetsReferenceNoUndefinedGlobal`，moejs 解析 73 个脚本，覆盖 index.html 经典脚本、`.src` 懒加载脚本、`import()` 模块与 `assets/plugins/*`）。批次 42 补上白名单的信任边界：新增 `testdata/browser_globals.txt`（Playwright 1.65.1，Chromium 159.0.8154.6 + WebKit 27.2，在 `http://127.0.0.1:<port>/` 安全上下文遍历 window 原型链取并集，1327 个名字，文件头记录版本、表达式与生成日期）；`jsglobals.txt` 的每一条必须出现在其中，页面名不能再被加进白名单消音；单测 `TestGlobalAllowlistNamesAreBrowserGlobals` | 完成 | `cbf959ac5`；守卫原样通过；探针复核：otel 注入 `toast()` 红；懒加载 `editor.js`、ES module `agentlive.js`、插件 `routing/client.js` 各注入未定义调用均红；跨脚本 `window.X` 定义能消除误报；把 `toast` 同时加进 `jsglobals.txt` 时新校验红；删掉 `browser_globals.txt` 的 `ClipboardItem` 也红；恢复后绿 |

| 43 | P36：路径包含判断归一。全仓库找到 lexical 版 12 份（dirent、library/skills、library/plugin、plugin/page、plugin/entry、appdir/blocked、appdir/appdir、uninstall、sessions/wsl、sessions/manage、testenv、backup）、realpath 版 4 份（plugin/page、plugin/entry、jsmod、library/plugin），另有多处内联同形状。新建第 0 层 `internal/pathwithin.Within`（Clean、目录名边界、Windows/macOS 不分大小写、空串为假、跨卷为假，且不在热路径分配）；realpath 调用方先把双方解析成真实路径再调用同一个函数（不另立实现）。删掉旧副本，迁移约 30 处调用。修 5 类缺陷：① delete 的路径含 `..` 时被判在目录内、根目录永远不匹配、尾部分隔符不匹配（sessions/manage）；② WSL 的 `under` 在空目录上把绝对路径判为真、`..` 逃逸被判在内、非 Windows 主机不认 `\`（sessions/wsl）；③ 以 `..` 开头的名字（`..foo`）被当成父目录（update/shellfn、library/mcp_npx、proc/fnm、provider/kiro、provider/claude_dirs、agent/preview 六处）；④ macOS/Windows 不分大小写的磁盘上，同一目录换大小写写就成了"在自身内部"，copyDir 会把技能文件清空（library）；⑤ 项目迁移时 cwd 的前缀判断在根目录（`/`、`C:\`）下用 `//` 前缀永远不匹配，且 `..` 未解析就拼进新路径（sessions/relocate_claude）。守卫 `TestPathWithinHasOneCheck`（AST：`filepath.Rel` + `".."` 比较；变量 + `string(filepath.Separator)` 前缀），白名单 1 条带理由，条目失效也红 | 完成 | 新增 `internal/pathwithin` 与 4 个缺陷提交（见 `git log`）；4 个旧代码上红的测试；改动包整包绿；全量/跨 OS 见「整合验证」 |
| 43 复审 | 主会话复审批次 43 时，在被删除的 `rel != "."`、`HasPrefix(p, dir+sep)` 行里，找到原本"不含自身"的调用点有 3 处被放宽（`Within` 把文件夹本身也算在里面）：`appdir.Blocked` 会点名不可写的家目录本身；卸载去重在不分大小写时，同一文件夹的两种写法互相"包含"，两条都被剔除，Data 两个都不删；`library.untar` 遇到指向目标目录本身的条目，会把文件写到目录上，导致整个安装失败（`is a directory`）。`c6f7e5f58` 恢复严格判断，卸载去重改为 `outermost()`。之后 ubuntu CI 又抓到 Linux 回归：rtk 和 update 的 `inFolder` 原来在所有系统上都不分大小写（它们判断的是 Windows 路径），迁到 `Within` 后在 Linux 上变成了精确比较。新增 `pathwithin.WithinFold` 修复（`ca7ff9e57`）。教训：语义表要逐个调用方核对"含自身"和"大小写"两栏，平台相关的语义要在对应平台上验证（Docker 里的 golang:1.26.10，以非 root 身份运行） | 完成 | 3 个新测试在批次 43 的代码上红（`Blocked = "<home>"`、`outermost = []`、`is a directory`）；`TestRTKWingetCustomLocation`、`TestInFolder` 在 ubuntu CI 上红，修后在 Linux 容器里，pathwithin、update、library、sessions、agent 等 12 个包都绿；本机全量 110 个包 EXIT=0 |
| 44 | CI 红的两个既有问题：#33（`TestClaudeBridgeSafeguardContextUpdates`：假 Claude Code 是 Python 脚本，在高负载的 macOS race 机器上 10s 内没回应 initialize）→ gateway 的 TestMain 把 `controlWait` 设为 1 分钟，生产值 10s 不变，`tuiInitWait` 在包初始化时已算好，也不变；`TestCanceledRequestAsksNoMoreDescriptions` 清理时报"目录非空"：被取消的请求先返回，它停掉的描述调用随后才写用量记录 → 由自己停掉描述的那条取消路径，也像已应答路径一样等它结束再返回（`vision.go` `describeKeyed`）。主会话最初用快照探针判断为"同一条记录被写了两次"，子 agent 查明是探针自身的读取顺序造成的假象：先记文件大小再读文件，中间写入的一行被打印了两次；append 次数与记录条数相符 | 完成 | #33：在假脚本开头注入 `time.sleep(11)`，逐字复现 CI 报错，修后通过；描述：新的 synctest 测试在旧代码上确定性红（`returned before the description it stopped ended`），`-race -count=20` 绿；gateway 整包 -race 1717s 绿 |
| 45 | P26：把手写的"按 mtime/size 缓存文件解析结果"收敛到 `filememo`。已迁移 3 处：agent `bundleInfo`（Info.plist）、sessions `ombCached`（bots.json 与 usage 行）、backup `autoSeen`。删掉各自的 stat 键、锁、map、上限和清理逻辑，读失败不再被缓存。不迁移 4 处：catalog `fileKey` 用流式哈希计算约 6 MB 的 catalog，迁过去会把整块字节加回启动峰值；proc 的 wrapper 缓存的 key 含名字，值来自子进程，失败按设计 1 分钟后重试，而 filememo 没有 TTL；gui `modelCounts` 与 agent `stampedRefs` 不是文件缓存，归 P32。同时修了一个只在全量里红的测试：`TestRevokedCodexRefreshedFirst` 读 Codex 的 auth.json（当前登录的是 work@）来当 old@ 的 token，两个假 JWT 只含 exp，同一秒生成时字节相同，测试是靠这个巧合通过的。现在改为读 old@ 自己保存的 token；`codexSignIn` 与 `codexWorkspaceSignIn` 也给每个账号签发各自不同的 token | 完成 | 三处新测试在"filememo 永远返回首次结果"的破坏下都红；子 agent 全量 110 包 EXIT=0；revoked 测试在两次登录之间注入 1.1s 后，修前 3/3 红、修后 3/3 绿，新 helper 配旧测试 3/3 红；provider 整包 157.7s 绿 |
| 46 | P46：日志只走一个脱敏出口。新增 `applog.Scrubbed` 按整行脱敏，`owl serve`/`owl web`、TUI 内嵌网关、tui 后台写入的 serve.log、GUI 的 stderr 都经过它；之前只有 GUI 的 app.log 文件会脱敏。applog 原有的 6 条正则删除，改用 redact。applog 覆盖、redact 却漏掉的形状（任意长度的 `?token=`/`?sig=`/`X-Amz-Signature`、没有数字的 Basic、payload 不以 eyJ 开头的 JWT、较短的 sk-/AIza/gh）放进只供 `redact.ScrubLog` 使用的 `scrubRules`，不进入 `Mask`/`MaskJSON`（外发给厂商的内容）和 `Scrub`/`ScrubJSON`（用户在 Sessions、归档里看到的自己的内容）。`OWL_DEBUG` 那一行去掉重复的 `c.Provider` 并截断错误；图片 URL 只打印 host 和 path；reference.md 中两处描述按代码修正。新增守卫 `TestStandardLoggerHasOneOwner`：applog 之外的非测试代码禁止 `log.SetOutput`、`log.New` 和导入 `log/slog`，写守卫时就抓到了 `gui_on.go` 的一处违规。复审返工两次：第一次把宽松规则放进了 redact 的共享规则表，外发内容里的 `?code=python` 会被改写；第二次只限定到 `Scrub`，但 `ScrubJSON` 会经过它，用户自己会话里的内容同样被改写。教训：派子 agent 改共享实现时，brief 中要先列出它的全部调用方 | 完成 | `TestScrubMasksEveryLogShape` 在旧 redact 上有 14 处红；`TestMaskSendsWhatTheUserWrote` 覆盖 Mask/MaskJSON/Scrub/ScrubJSON，在两个返工前的版本上都逐个样本变红；把 `Scrubbed` 换成原样输出后，3 个 stderr 测试变红；守卫用注入探针和失效的白名单条目验证都会红；redact、applog 在 -race 下 37.7s 绿；每行日志的脱敏耗时由 6µs 增至约 11µs，分配从 71 次降到 37 次 |
| 47 | P50：环境开关各收成一处。`DO_NOT_TRACK`/`OWL_NO_STATS` 原来在 stats 和 provider 各判断一次，现在下沉为 `settings.StatsOff()`；partner 计数改用 `settings.UsageStatsOff()`，在前者基础上再加 `NoUsageStats`，语义与原来逐条核对一致。`OWL_OTEL_*` 的变量名清单由 settings 的 `OTelEnvNames()` 唯一提供，GUI 的提示直接读它。新增守卫 `TestEnvSwitchesHaveOneHome`：这三类字面量只能出现在 settings；白名单只有 2 条，都是传给 Claude Code 自己的环境变量 | 完成 | 去掉 `NoUsageStats` 后 `TestStatsOffSwitches` 红；GUI 清单少一项时 `TestOTelEnvHintCoversEveryVariable` 红；守卫在注入字面量、失效白名单、删除白名单条目三种破坏下都红；子 agent 全量 110 包 EXIT=0 |
| 48 | P48/P49：日志限频归一。gateway 的 29 行 `refused` 日志改由 `logRefused` 统一输出，格式统一为 `refused METHOD PATH from SOURCE: WHY`，限频复用 `failedCallLine` 原有的去重逻辑，这部分逻辑抽成 `repeatLog`；`failedCallLine` 的输出逐字节不变。插件输出改用新的第 0 层包 `internal/lograte`（每分钟 60 行，单行最多 2000 B）：plugin host 的 stderr 和 agentplug 的 console 原来都不受限，现在接入并带上插件名；middleware 的限额和格式保持不变。`drainStderr` 遇到被限流的行仍会继续读取，子进程不会卡住。复审补了一处：refused 的 key 里含有远端可以任意控制的路径，`repeatLog` 在已满 256 条且全部未过期时会继续增长，现在改为整体清空，内存有了上限。同时修了 64d326eab 上 CI 的两个红：`TestRefusalAfterShownThinkingGoesToTheNext` 把流中 `created` 时间戳 1796130121 里的 `1301` 误当成拒绝码；`TestCCUsageReadInPlace` 的 `AllocsPerRun` 把其他 goroutine 的分配也算了进去，为此新增 `testenv.Allocs`，取多轮最小值 | 完成 | 1000 次 refused 一分钟只记 1 行，下一行写出 1000 次；插件输出 10000 行时，日志最多 60 行，子进程正常退出；限流、截断、`continue` 改成 `return` 三种破坏都会变红；一分钟内 10 万个新路径时 map 不超过 256，去掉清空逻辑就红；正则退回普通子串时 `TestRefusalCodeIsTheCodeAlone` 红；`Allocs` 只量 1 轮时把噪声计为 200 而变红；树 16e159146f1a 全量 111 包 ok，gateway -race 1759s 绿 |
| 49 | P47：日志里的账号标识遮盖。新增 `redact.LogAccount`：邮箱保留首字符和域名（`a***@example.com`），不是邮箱的 login、显示名、id 只保留首字符（`o***`），已遮盖过的值再处理结果不变。provider 34 处、gateway 7 处 `log.Printf` 的参数改为调用它，`c.label()` 在日志里改用 `c.logLabel()`。google.go 原来把账号哈希后写进日志，现在也改用 `LogAccount`，哈希只保留作内存里的去重键。没有改动的：`/api/providers` 和 CLI 给用户看的完整账号，两条路径各有一个一致性测试锁住；usage.jsonl、logins.json、发给厂商的字段；会同时显示给用户的 `fmt.Errorf`。新增守卫 `TestLogsNameAccountsMasked`：`log.*` 的参数里出现 `.User`/`.Email`/`user` 而没有经过 `LogAccount` 就报错，白名单为空。同批单独修了一项：`TestHostRunsAsOwlBun` 只给 1 分钟时限，而 host 自身的 init 允许 2 分钟，在负载下会误报失败；把 bun 延迟 65s 注入，在 62.02s 复现出同样的错误，时限改为 3 分钟后通过。第一次全量里 provider 有一次卡住，没能复现，也没有拿到栈，记为 #55 | 完成 | 守卫：把 `LogAccount(a.User)` 改回 `a.User` 会红，失效的白名单条目也会红；provider 单独跑，head 151.3s、基线 151.5s 都绿；诊断全量 111 包 ok；gateway -race 1752.7s 绿；两个平台 vet 都是 0 |
| 50 | P55：失效标记读不出时按"未知"处理。Claude 的 `claudeOwnRefused` 改用 `readLoginsKnown`。Copilot 的 `copilotLogins` 在 logins.json 读不出时，把 own 账号标为未知，`copilotApp.session` 在任何交换前拒绝发送，chat、models、Auto 都不再发出。抽出共享的 `loginsMarks`（读失败按 `fileLookRetry` 稍后重读）和 `loginsUnknownText`，revoked、Claude、Copilot 三处共用。文件可读时行为不变，有已标记和未标记两种样本锁住 | 完成 | 两个新测试在旧实现上变红（"a read that failed was taken as not refused"）；删掉 unknown 判断后，Copilot 的假 token 端点被请求；provider 154.6s、gateway 902.3s 绿；全量 111 包 ok |
| 51 | P63：冷启动时 logins.json 读不出，不再被覆盖。唯一的写入口 `writeLoginsTold` 在写之前重新确认读取状态。如果文件存在、本身和 .bak 都读不出、本进程也从没读成功过，而文件里有内容，就拒写，返回 `ErrLoginsUnknown`，错误里说明原因、文件路径和恢复办法，文件字节保持不动。空文件、只有空白、全 0 字节（`lastgood.Blank`，#1505 崩溃后的情况）没有可以恢复的内容，照旧先另存再写。文件可读、文件不存在、本进程之前读成功过（内存里有完整列表）这三种情况行为不变。生产代码里共 38 个写入调用方：16 个忽略返回值，拒写时什么也不写；22 个把错误原样展示给用户。复审返工一次：第一版对全 0 文件也一律拒写，用户会一直无法登录，而且改写了锁定 #1505 的测试；现已恢复原测试 | 完成 | 用一段截断的真实形状 JSON 做测试（Claude、Codex、Grok 账号，在最后一个 refresh token 处截断）：去掉闸门后，两个冷启动测试变红，文件被改写成只剩 own 账号；把闸门改成一律拒写后，原样的 #1505 测试变红；provider 154.3s、gateway 919.3s、gui、cli 绿；全量 111 包 ok |
| 52 | P56：gateway key 的模型判定收成一处。新增 `keyRefAt`/`keyRefuses`：组用 `groupGiven` 判断，单个模型用 `modelAllowed` 判断；原有三种写法共 14 处，全部改为调用它，各处拒绝时返回的状态码和错误文本不变。可见列表的过滤和计数共 4 处，作为白名单保留。修了两个真实缺陷：Codex 的 follow 调用和 alpha search 把 `group/...` 当作首个成员来判断，key 只拿到组时被误拒，只拿到首个成员时反而能用整个组。新增守卫 `TestKeyModelCheckHasOneOwner`，以及行为测试 `TestKeyRefusesUnheldModelsOnEveryRoute`：覆盖 32 条会转发到厂商的路由，受限 key 请求范围外的模型或组时，请求不得到达假厂商；另有 7 条路由测了"成员都已持有但组本身没授权"的情况；跳过的 16 条路由各写明原因。同一批修了 5481d61b3 上 CI 的红：fx 测试遗留的后台汇率刷新打到了下一个测试的假服务器上，现在 `Reset` 先等它结束 | 完成 | 两个缺陷测试在旧代码上 6 个红；`modelAllowed` 改成恒真后，所有被测路由都红；`groupGiven` 改成恒真后，7 条路由红；fx 注入 1ms 延迟，修前 20 次红 2 次，修后 40 次全绿；gateway -race 1817s 绿；树 da9cdbed4e1c 上全量 111 包 ok |

### 整合验证

| 头 | 覆盖 | 结果 |
| --- | --- | --- |
| `da6056516` | 批次 1–8、10 | `go test ./...` 106 包 ok，EXIT=0（gateway 1034s） |
| `e490ead79` | 批次 1–13 | `go test ./...` 106 包 ok，EXIT=0（gateway 1019s、agent 354s、provider 248s）；gofmt 空；`go vet` 与 linux/windows 的 vet、build 均 0 |
| `4c0ee7713` | 批次 1–16 | EXIT=1：105 包 ok，`internal/routes` 2970s 超时（批次 18 的根因）；其余含 gateway 1033s、agent 356s、provider 254s 均 ok |
| `b7d16b201` | 批次 1–21 | EXIT=1：105 包 ok（gateway 1104s、agent 466s、library 377s、provider 327s、gui 286s、cli 123s），唯一红 backup `readonly-store`（批次 19 丢掉只读检查）→ `0a78aebd0` 修，access 与 backup 整包复跑绿 |
| `cc04ac8e9` | 批次 1–25 | `go test ./...` EXIT=0，108 包 ok（gateway 1027.281s、agent 372.212s、library 288.566s、provider 266.974s、gui 239.528s、cli 114.056s；backup、access 绿）；gateway/provider/access/mtls -race 另跑。`-race`：gateway 1656s ok、access ok；provider 三处 DATA RACE，main 上对照同样红 → 批次 27 |
| `e134ad8e9` | 批次 1–27 | `go test ./...` EXIT=0，108 包 ok（gateway 1022s、agent 372s、library 294s、gui 276s、provider 252s、cli 121s）；provider/catalog -race 在批次 27 分支零竞争，gateway -race 在批次 26 分支绿 |
| `47ed6f660` | 批次 1–28，全仓库 `-race` | EXIT=1：104 包 ok；agent、cli、gui、sessions 红（14 处 DATA RACE + 2 个 -race 下的分配界限）。main `fffe354ff` 同 4 包对照同样全红（15 处）；逐类核对：Zone 对 sweepStale、endProbesOnSignal、serveFollow、appendBinary、WSL 首等、Codex 线程在两边都有，gui `Version` 一处只在本次出现但代码未被本轮触及、同一类 → 无本轮回归；→ 批次 29 |
| `cb08fb44a` | 批次 1–30（最终） | `go test ./...` EXIT=0，108 包 ok（gateway 1013s）；全仓库 `go test -race ./...` EXIT=0，108 包 ok，零 DATA RACE（gateway 1844s、provider 319s、usage 219s）——main 上既有的 4 包 -race 红已清零 |
| `56b18ef9e`/`733a388ff` | 批次 1–33 | 本机全量 EXIT=0（108 包）；本机全仓库 -race 红在 provider `TestClaudeAllSignedOutStaysListed`（`isolate` 在后台读取结束前就还原了它设的假值，main 上既有、偶发）→ `0b96a8288` 修，新测试在旧代码上 -race 红。CI 在 `55b38f566` 上 gateway 超时 20m（ubuntu 与 macOS gateway 分片）：批次 32 的两个测试清理时把 `sticks.m`/`checkpoints.m` 置 nil，下一个被应答的请求持锁 panic，`opened()` 死锁——本机全量的测试顺序没有把它们排在同一进程里，所以没撞上；→ `733a388ff` 改为保存并还原原值，旧测试配对运行能复现挂起。`733a388ff` 的 CI Test 一次通过 10/10（含 race），发布为 v0.2.45 |
| `0c2c1d82a` | 批次 1–35 | 全仓库 `-race` EXIT=0，108 个包 ok（gateway 1837s）；普通全量 106 个包 ok，`TestHostRunsAsOwlBun`（plugin）与 `TestAccountNameOfAPluginAccount`（provider）两个包同时在启动插件宿主时等满 62.03s 后超时；单独运行各 3 次都在 2 秒内通过，代码未被本轮改动，已登记 #53 |
| `a1b0feacb`/`d0afc8341` | 批次 1–35 | CI GUI 在 `a1b0feacb` 上全绿（批次 34 的菜单合并）；Test 只红在 pii 的 `TestGPUTimeoutStaysOnGPU`（上游 magpie#4233 也是这个红：重试后的正常应答被 300ms 卡住）。`d0afc8341` 改为只让设计成卡住的请求用 300ms：在假 pf-serve 应答前注入 400ms，旧测试复现了 CI 上的同一条报错，新测试通过。`d0afc8341` 的 CI Test 一次通过 10/10，发布为 v0.2.46 |
| #53 结论 | — | 那次全量 03:02 的两处 62s 超时已查明：同一时刻 macOS 的 syspolicyd 崩溃（`/Library/Logs/DiagnosticReports/syspolicyd-2026-11-30-030213.ips`，SIGSEGV，栈 `SecStaticCodeCheckValidity → cdHash → architecture()`，`consecutiveCrashCount: 6`），它正在做的 Gatekeeper 扫描一直没有结果。11-23 以来共 10 份同样的报告，11-29 测试替身卡在 `_dyld_start` 的那次多半也是它。注入 61s 能逐字复现报错。不改 owl：预热不可靠（已经跑过一次的 bun 也被卡），而用户真实遇到时 60s 启动失败本来就是该报的错。证据已写在 #53 上 |
| `caeb34839`/`55995d1ac` | 批次 1–38 | GUI 在 `caeb34839` 上全绿（批次 38）；Test 只红在 `TestResponsesSocketQueueIsBounded` 清理时的"目录非空"。用探针（测试结束时对配置目录拍快照，3 秒后再拍一次比较）抓到服务器关闭后 `usage.jsonl` 才被写入，根因在生产代码：Responses socket 因排队消息过多而结束时，没有等这一轮结束（`<-done`），而另外两条退出路径都等了。于是 `drain`（网关交接或退出时等待的就是它）可能在这一轮被取消请求的用量记录写入之前就返回，记录可能丢失。11-28 的 `efa313af9` 当时把它归因到假供应商。`55995d1ac` 补上等待，新测试在旧代码上加注入延迟会红；gateway 整包普通 920s、-race 1821s 都通过。CI Test 一次全绿，发布为 v0.2.48 |
| `84f070fd0`/`62367d86e` | 批次 39–40，#54、#27 的诊断 | 整合后在本机跑了 gateway 918s、provider 165s 整包，以及 `.`、cli、gui 守卫，都绿；CI 的 Test 却红在 `internal/retryafter` 的 `TestRetryAfterHasOneParser`：移植过来的上游 Copilot ToS 代码自己手写了一份 Retry-After 解析，而我只跑了挑出来的包，守卫所在的包没跑到。`62367d86e` 改用 `retryafter.Parse`，X-Ratelimit-Reset 的解析登记进白名单；推送前本机全量 `go test ./...` EXIT=0，108 个包 ok（gateway 1010s、agent 385s、gui 312s、library 290s、provider 259s、cli 113s）。GUI 在 `84f070fd0` 上第一次红在 #27（ubuntu WebKit 的 click-scroll），重跑第 2 次才绿，已记在 #27 上。教训：移植上游代码要跑全量，因为守卫散在各自守护的包里 |
| `arch/pid-exists` | 批次 41 | `scripts/heavy.sh go test -timeout 45m ./...` EXIT=0，109 包 ok（pidexists 2.7s；其余包来自同一棵树前一跑的缓存，实跑数：gateway 1034.9s、agent 451.2s、gui 360.6s、provider 277.4s、cli 257.6s）；gofmt 空；windows 与 linux（`-tags nogui`）全量 vet 0 |

| `arch/path-within` | 批次 43 | `scripts/heavy.sh go test -timeout 45m ./...` EXIT=0，110 包 ok（pathwithin 1.2s、gateway 1051.8s、gui 453.5s、agent 439.5s、library 437.3s、provider 283.5s、cli 265.6s、plugin 224.4s、sessions 140.0s、update 34.3s）；gofmt 空；windows 与 linux（`-tags nogui`）全量 vet 0 |

## 全仓库一致性审计（2026-11-30）

按"整个代码库"而不是逐项做的检查，方法与结果：

| 类 | 方法 | 结果 |
| --- | --- | --- |
| 同构函数 | AST 规范化（标识符、字面量占位）+ 函数体哈希，5999 个非测试函数 | 17 簇：13 簇合并（批次 37），4 簇判为语义不同而保留 |
| 读失败即未知 | AST：同函数读文件后丢弃 `json.Unmarshal` 错误 | 42 处：25 处写入端已有 `KeepUnparsed`，9 处派生缓存，7 处别的应用的文件，1 处同函数刚写；守卫 `TestNoSilentStateParse` |
| 写者覆盖坏文件 | 逐包追踪读者与写者（批次 32），26 处修复，其余逐项排除 | 守卫：写入端约定 + 批次 36 的解析守卫 |
| 分层与循环 | `layersHere` 在每包测试运行，`layers.txt` 为唯一来源 | 无跨层违规；Go 不允许循环导入 |
| 包级测试状态 | 清理置 nil/零值（`cleanupZeroHere`）、不持锁写、后台读取前还原 | 三处修复，守卫零白名单 |
| 整体替换文件 | `TestNoHandRolledAtomicWrite`、`TestNoPlainWholeFileWrite` | 白名单逐条有理由 |
| 包级正则、文件夹环境变量、子进程、时区 | 各自的 AST 守卫 | 全仓库通过 |
| 同名文件 | 扫描非测试代码里出现在不止一个包的文件名字面量（20 个） | 2 个是同一个 owl 文件，已收成唯一来源（批次 39）；其余是别的应用的同名文件，不合并 |
| 重试判定 | 列出候选循环里所有"同一候选再问一次"的分支（`i--`），以及 `passing`、`busy` 的条件 | 两份清单收成 `sameAskKindOf` 一份；补上错误帧和空回复；上游同类修复移植 3 个（批次 40）。剩下的缺口记在已知问题里 |

## 任务池

按价值/风险排序。「证据」是发现时的扫描结果；动手前要重新核对。

| # | 候选 | 价值 | 风险 | 证据 / 备注 |
| --- | --- | --- | --- | --- |
| ~~P1~~ | （批次 1 完成）手写"临时文件+重命名"约 70 处，固定临时名（`.tmp`、`.owl-tmp`）在网关与 GUI 两进程同写时互踩，且无 fsync（#1505 同类） | 高 | 低 | → 批次 1 |
| ~~P2~~ | （批次 2 完成）依赖方向无机器约束 | 高 | 低 | |
| ~~P3~~ | `agent`/`library` 导入整个 `gateway`。设计（2026-11-29）：A 地址与凭据契约（`URL` `Token` `TokenFor` `Port` `Version` `AgentPath` `CodexPath` 等）→ 新建第 1 层包；B 纯模型知识（`AsksAdaptively` `ByStrength` 等）→ `catalog`，`AutoMode*` `AntigravityModel` → `provider`；C1 WSL via → `wslrun`；D MCP hub 契约 → 新建第 0 层包；C2/C3 网关策略与活状态 → 启动时注入；C4 `Desktop*` → 抽包或止步。阶段 0 已由批次 12 反向定案：init 注册是标准方式（不是改为 cli 显式接线） | 高 | 中-高 | 见「待确认」1、2 |
| ~~P4~~ | （批次 15 完成，遗留见下）改写别的应用文件却没走 `edit` 的地方（如 `sessions` 改 Codex rollout） | 中 | 中 | 批次 1 子 agent 会单列 |
| ~~P5~~ | `detach`、`contains` 于批次 6 完成；`alive(pid)` 于批次 41 收成 `pidexists.Exists`（4 份：codexrelay、handoff、dirent、gui；`update` 的 unix 版是另一种语义，保留）。只剩逐字相同的 `oneLine` ×5，收益小、未做 | 低-中 | 低 | 批次 6、批次 41 |
| P6 | 前端报错展示 4 种写法（`statusErr` 90、`statusTErr` 24、内联 `status(e.message,"err")` ≈70、内联 `status(t(e.message),"err")` 28）；otel 页调用未定义的 `toast()`（bug） | 中 | 低 | → 批次 3 |
| ~~P8~~ | 前端短数字格式化 7 个实现（`fmtN` `fmtK` `tokens`×2 `compact` `count` `ctxShort`），K/k、小数位、万/亿各不相同 | 中 | 中 | 显示会变，需逐处截图对比；先定标准格式（产品层面：是否全部支持万/亿） |
| ~~P9~~ | 前端菜单两套状态机：`protoMenu`（`holdMenu`）与 `agentMenu`（`openRowMenu`，plugins 10 处调用），调用方常要两个都关 | 中 | 中 | app.js:4011–4096、14284 |
| P10 | （评估后不做）routing 插件 6 处直接 fetch：都是有意的——404 表示"已过期"、长轮询 `wait=1`、批量标题请求失败即放弃、历史加载整体包在 try 里静默；改走 `api()` 会带上状态栏报错，改变行为 | — | — | plugins/routing/client.js:2885 3279 3559 3622 3649 5099 |
| ~~P11~~ | ~~localStorage~~ → 不做，见下 | | | |
| ~~P12~~ | （批次 5 完成，批次 42 复核并补上白名单信任边界）前端未定义全局变量无检查（otel 的 `toast` 就是这样漏到发布的）；CI 不跑 GUI 套件 | 高 | 中 | 守卫 `TestAssetsReferenceNoUndefinedGlobal` 解析 73 个脚本；`jsglobals.txt` 必须包含于浏览器生成的 `browser_globals.txt` |
| ~~P13~~ | （批次 14 完成）7 份"克隆 DefaultTransport→`Proxy=netproxy.Func`→`netproxy.Dispatch`"配方（bark、mcpauth、update、agent/installrun、pii、library/mcp_check、gateway/mcp） | 低-中 | 低 | 差别只在超时/TLS/外层包装 |
| P14 | （调研完成 → 批次 14）未设 Transport 的客户端：前提修正——`Func` 自己读 ctx 的代理选择，所以未设 Transport 不丢 provider 代理；丢的是按代理隔离连接池、HTTP/1 回退、IPv4 重试、probelog。真问题：devin_images.go:33（ctx 无代理标注，确认）、chatgpt_api.go:73（probelog 漏记）；factory.go:44 待确认。技能/RTK/CLI 更新下载不读 PluginProxy（设计不一致，待定） | 中 | 中 | |
| P15 | （评估后不做）Retry-After 解析 5 处：上限与范围各有用意（otlp 封顶 60s、gateway 另读厂商的 ratelimit-reset 头、ghtoken 读 X-RateLimit-Reset），合并会改变其中至少三处的行为；唯一缺口是 provider/subscription_usage.go 不认 HTTP 日期格式，目前无厂商这样发，未改 | — | — | |
| ~~P16~~ | （批次 6 完成）`detach(cmd)` 4 个包 7 份相同实现（update、codexrelay、uninstall、tui）→ `proc.Detach` | 低-中 | 低 | `proc.Detach` 在 `detach_other.go`/`detach_windows.go` |
| ~~P17~~ | （批次 6 完成，5 份 / 74 处调用）`contains` = `slices.Contains`（provider、agent、sessions、mcpauth；`library/rtk.go:68` 同名不同义） | 低 | 低 | 四个包已无 `func contains` |
| ~~P18~~ | （批次 4 完成）文件夹类环境变量绕过 `appdir.Getenv`（不检查绝对路径）：update/cli_path.go:177 326 344、daemon/systemd.go:20、agent/cliupdate_shim.go:84、agent/claudescience.go:86 | 中 | 低 | code-standards 已有规则，缺守卫 |
| ~~P20~~ | 核心 `i18n.js` 2.2MB，4 种语言同载（zh 6、zh-TW 4677、ja 9332、de 13989 行起）；按语言拆分每个用户少载约 1.6MB。插件页已有就近的 `owl.strings({...})` 机制 | 中 | 中 | 改变资源加载方式，需评估 Go 侧对 i18n.js 的读取（api.go、traymenu.go、quota_alert.go）与 `i18n-keys` 测试 |
| ~~P19~~ | （批次 10 完成）按字节截断会切断 UTF-8 的 `clip`：oidc/verify.go:133、gateway/claude_warmup.go:536 | 低-中 | 低 | 先确认是否会显示给用户 |
| ~~P21~~ | （批次 8 完成）设置页保存 `Merge` 是手抄黑名单：Settings 新增字段若忘了抄回，每次保存清零（靠反射测试兜底） | 高 | 中 | → 批次 8 |
| ~~P22~~ | （批次 9 完成）网关路由的属性（只读 key 可否访问 `readOnlyRoutes`、key 并发槽 `keySlotRoutes`）与注册 `routes()` 分处两表；可在 `routeMux.HandleFunc` 注册时声明并要求每条路由表态 | 中 | 低-中 | 运行时本就按 pattern 查表；`clientPrefixes` 按前缀、LazyCat manifest 是文档，语义上不并入 |
| ~~P23~~ | （批次 11 完成）新增 agent 要改 3–7 处（`onMachineAll`、`library.targetOf`/`noLibrary`、`agentenv.Vars`、图标、`skillsCounted`、TUI 中文）；可把 NoLibrary/EnvVars/GenericIcon 等声明到 `Agent` 结构体上 | 中 | 低-中 | 均已有守卫兜底，收益是局部性 |
| ~~P24~~ | ~~前后端默认值~~ → 不做，见下 | | | |
| P25 | 两个流式 rollout 写者的剩余差异：rename 拆硬链接、不保留属组、（`steady.Rename` 一项已改）、不回收崩溃留下的 `.owl-*` 临时文件 | 低-中 | 低 | 批次 15 发现 |
| ~~P26~~ | （批次 45 完成，access/mtls 自批次 21 起已用 `filememo.ReadNow`）手写的 mtime/size 解析缓存：agent `bundleInfo`、sessions `ombCached`、backup `autoSeen` 已迁移；catalog `fileKey`（流式哈希，避免启动峰值）与 proc wrapper（子进程结果，失败 1 分钟后重试）按设计保留 | 中-高 | 低-中 | 批次 17、批次 45 |
| P27 | 两套 stamp+TTL 泛型缓存（gateway/stamped.go、agent/route.go `stampedLists`）语义几乎相同 | 中 | 低 | → 批次 17 |
| ~~P28~~ | ~~安全状态文件读写~~ → 批次 19（lastgood 明确不引入，理由见进度表） | | | |
| ~~P29~~ | ~~镜像文件~~ → 批次 25（"失败记成已读"缺陷类已修；三处合并规则各异，不合并实现） | | | |
| ~~P30~~ | ~~文件状态戳 helper 6 份~~ → 不做，见下 | | | |
| ~~P31~~ | ~~`os.WriteFile` 原地覆盖守卫盲区~~ → 批次 20 | | | |
| P32 | 同模式未合并的 stamp 缓存：`agent.stampedRefs`（另有 4096 上限）、`gui.modelCounts`；`agent/applied.go`、`dsh.go` 形状不同 | 低-中 | 低 | 批次 17 发现 |
| ~~P33~~ | ~~鉴权路径剩余读写与缓存~~ → 批次 21 | | | |
| ~~P34~~ | ~~Retry-After 解析~~ → 批次 22 | | | |
| P35 | "不存在时先 `os.WriteFile` 建空文件、再 `edit.SetJSON/WriteAtomic`"两步写（Crush、Cline、Copilot、dsh、OpenClaw、Penguin、ZCode、Aside、daemon、lastproviders），两步之间退出留下空配置；`grok_install.go` 用 `O_APPEND` 原地追加；`update/launcher.go` 固定临时名 `.owl-new` | 低 | 中 | 批次 20 发现；中间态是合法的最小模板文档而非空文件，风险低于初判 |
| ~~P36~~ | （批次 43 完成）路径包含判断 lexical 版 8 份（library、uninstall、plugin、jsmod、appdir×2、testenv、dirent、backup），在"含自身""大小写折叠"上各异；realpath 版（plugin/page、library/plugin）另一语义。归一为第 0 层 `internal/pathwithin.Within`（realpath 调用方先解析再传），修掉 4 类缺陷（见批次 43），守卫 `TestPathWithinHasOneCheck` | 低-中 | 中 | 语义表与缺陷证据见批次 43 |
| ~~P37~~ | ~~SSE 事件切分~~ → 批次 24 | | | |
| P38 | 其余跨包相同小函数：cli/tui `fmtTokens`、`pad`；`codexrelay.alive`/`update.alive`；`library`/`update` `settingChanged`；`agent`/`library` `dshDocStart`；`daemon.sameFile`/`sessions.sameFolder`；`library.isDigits`/`provider.allDigits`；`cli`/`gateway` `fileURI`；`agentplug`/`middleware` `errText` | 低 | 低 | 多为 3–10 行，合并多半引入跨层导出，收益小 |
| P39 | SSE 的 Reader 系解析器在截断流上的结果各异（`library.sseEvents` 丢弃无空行收尾的末事件，`readSSE`、search_glm 在 EOF 送出）；CR-only 行结束、流首 BOM 均未实现 | 低 | 中 | 批次 24 发现；无已知厂商触发 |
| ~~P40~~ | ~~读失败缓存到路径变更~~ → 批次 26 | | | |
| ~~P41~~ | 读失败后紧接写入会以空内存映射整体覆盖文件（`keepPlugIcon`、`quotas.json`、`about.json`、pii `saveCache`）：既有，批次 26 未加重；彻底防丢需"未成功读出前不覆盖"或先留存坏文件（`lastgood.KeepUnparsed`） | 中 | 中 | 批次 26 发现 |
| ~~P42~~ | ~~安全路径读失败未拒绝~~ → 批次 28 | | | |
| ~~P43~~ | 测试给导出函数变量赋值 79 处（`usage.Clock`、`provider.Described`、`mcpauth.Changed` 等），被后台协程读的会是下一个 -race 红；`mcpauth.Changed` 由 library init 接线、在登录路径调用，优先核查；`time.Local` 仍在 usage 两个测试里被写（白名单） | 中 | 中 | 批次 27 发现；批次 29 以全仓库 -race 实证修掉会撞上的那些，其余赋值未被后台读到 |
| ~~P44~~ | `site/worker.test.mjs` 期望 sitemap 为 `usemagpie.ai`，本 fork 是 `github.com/istoo/owl`：品牌差异下的既有红（CI 的 site 步骤） | 低-中 | 低 | 批次 28 发现；需确认 fork 的站点域名（产品决定） |
| ~~P45~~ | usage 包仍以 `time.Local` 的指针身份为缓存键（`f.Zone == time.Local`、`Zone()` 返回 `time.Local`），两个测试仍写 `time.Local`（globalSwap 白名单）；gui `quota_alert`/`context`/`sessions` 读 `time.Local`（测试不换时区） | 低-中 | 中-高 | 批次 29 发现；迁 localzone 需改缓存键语义 |
| ~~P46~~ | （批次 46 完成）日志不脱敏与多套脱敏规则；`OWL_DEBUG` 那一行的缺陷；单一日志出口没有守卫 | 高 | 小-中 | 批次 46；崩溃栈（`debug.SetCrashOutput`）和 launchd 直接写 fd 的输出仍不经过脱敏，记为 P53 |
| ~~P47~~ | （批次 49 完成）日志里的账号标识改为通过 `redact.LogAccount` 遮盖，并加了守卫 | 中 | 中 | 批次 49；残余风险：`failedCallLine` 打印的厂商错误文本里可能带有 `p.ID (user)`，守卫查不到 |
| ~~P48~~ | （批次 48 完成）插件输出进日志的三种策略统一到 `lograte` | 中 | 小 | 批次 48 |
| ~~P49~~ | （批次 48 完成）29 行 `refused` 日志统一由 `logRefused` 输出并限频 | 中 | 小-中 | 批次 48；`allow.go` 中两处逐字相同的调用点仍可合并，但已共用同一限频器 |
| ~~P50~~ | （批次 47 完成）环境开关的两份实现：`DO_NOT_TRACK`/`OWL_NO_STATS`、`OWL_OTEL_*` 变量名 | 低 | 小 | 批次 47 |
| P51 | 日志位置与轮转：launchd 的 serve.log 路径写死，不走 `appdir.Logs()`，便携模式下不一致；serve.log 不轮转；`owl log` 不列 relaunch.log；`lastgood.KeepUnparsed` 失败被 lastgood 和 4 个调用方各记一次 | 低-中 | 中 | L10/L11 |
| P52 | 前端错误进不了 app.log：没有全局 `onerror` 或 `unhandledrejection`，`console.error` 有 6 处；测试捕获日志的写法不统一（21 个文件直接调用 `log.SetOutput`） | 低-中 | 中 | L13/L14 |
| P53 | 崩溃栈和 fd 直写绕过脱敏：`debug.SetCrashOutput` 把 runtime 的 panic 栈直接写进 app.log；launchd 的 StandardOut/ErrorPath 接的是进程 fd，panic 时 runtime 直接写 stderr，也不经过 `Scrubbed`；redact 原有的 `key=` 规则遇到较长的值时，会把后面的查询参数一起遮掉（只是多遮，不会泄露） | 中 | 中 | 批次 46 发现；panic 栈一般只含函数参数的地址，泄露密钥的可能性低 |
| ~~P54~~ | （批次 48 完成）测试中的分配计数：76 个测试文件直接用的 `testing.AllocsPerRun` 会把其他 goroutine 的分配也算进去（`TestCCUsageReadInPlace` 在 CI 上把 1 次测成 4 次）；已全部迁到取 5 轮最小值的 `testenv.Allocs`，两个重复的 `leastAllocs` helper 一并删除 | 中 | 中 | 批次 48；`raceOn` 分支与数值上界原样保留；`TestAllocsThroughTestenv` 守卫禁止非 testenv 测试再直接调用 |
| ~~P55~~ | （批次 50 完成）Claude、Copilot 失效标记读不出时按"未知"处理，不发送 | 中 | 小 | 批次 50 |
| ~~P63~~ | （批次 51 完成）冷启动时读不出的 logins.json 不再被只含 own 账号的列表覆盖 | 高 | 小 | 批次 51 |
| P64 | 读失败当成"没有"的其他读取点：`ClaudeLoginVersion` 读不出时返回 ""，可能漏记失效标记；`chatgpt_api`、`copilot_entitlement`、`qoder`、`workbuddy`、`google`、`plugin_accounts` 的账号查找读不出时当作"没有账号"，不会发出请求，但会静默跳过额度刷新；已知失效的 Copilot 账号重启后第一次仍会被发送 | 中 | 中 | 批次 50 发现 |
| ~~P56~~ | （批次 52 完成）key 模型判定收成 `keyRefuses`，加了守卫和全路由行为测试 | 中 | 中 | 批次 52 |
| P57 | 路由访问级别只声明了一半：远端免 key 的 8 个豁免是 lanGuard 里的路径谓词；"只许本机 / 只许共享"散在约 29 处 handler；"是否来自浏览器"有 5 种写法，Host 判定 2 套，"本机"判定 3 套，"是否带有效 key"有 4 种写法（A1–A5） | 高 | 大 | 给 `routeAccess` 加 reach 枚举，不声明就 panic；本机、浏览器、Host 的判断各收进一个文件，并写清语义表。A5 中"本机另一个 OS 用户经 LAN IP 访问时豁免 mTLS"的语义需确认 |
| P58 | 凭证失效标记：Claude、Copilot、revoked 共用 `savedLogin.Refused`，但三者编码各不相同；凭证摘要函数有 5 个（C1） | 中 | 中 | 统一成一个 `refusedMark`，并兼容读取旧格式 |
| P59 | 刷新加锁不一致：Codex 的 `savedTokenMu`/`codexMu` 拿不到锁 10 秒后就无锁继续，可能并发轮换 refresh token；`siwcMu` 用 LockStrict，mcpauth 拿不到锁先复查再报错（C3） | 中 | 小 | 改为 LockStrict 或"拿不到就复查"；Kiro 是否轮换 refresh token 待核实 |
| P60 | keychain 读取有 5 处、错误语义 4 种；Codex 的 keyring 模式被 `CodexSignedInAccount` 等 3 处绕过，直接读 auth.json；`keychainPut` 在三种情况下把密钥放进 `-w` 参数（D1/D2 及审计第六节） | 中 | 中 | provider 内只留一个 keychain 实现，加 AST 守卫；`-w` 的取舍需确认 macOS 是否允许其他用户读进程参数 |
| P61 | 认证小项：两份令牌桶（auththrottle/join）；StepFun 手写 JWT 解码；Codex 的 5 分钟过期提前量写死了 3 次；codex-signin-gone.json 不经 steady 读取；logins.json 有两套降级语义；只读拒绝文案手列 6 条路径；`takeAgentPath` 连续调用两次；没有 gateway-access 设计文档（B4/B5/C4/D3/D4/E1/E2） | 低 | 小 | 合成一批 |
| P62 | `Identity` 的能力字段如何从发行者继承，有两种表示，而且没有字段覆盖守卫：新增能力字段时可能漏掉继承规则（B3） | 中 | 小 | 加反射守卫，每个字段都要登记为"折叠 / 指针 / 不继承 / 禁止"之一 |

已评估、不合并（语义不同）：`samePath` 8 份（大小写/符号链接/空串语义各异；其中 update/cli_path.go:247、daemon/daemon.go:420、sessions/workbuddy.go:83 三份逐字相同可合并）、`hostOf` 6 份（含 SSRF 防护版）、gateway 里 9 组限流/额度正则（分级设计，#1944 有回归在先）、SSE 逐行改写器（要保留原字节）、确认框两套（ask sheet 承载富内容）、`settingSwitch` 与 `ui.toggle`（等服务端确认 vs 本地先翻转）。

## 已知问题（未处理）

- `internal/provider` 的 `TestRevokedCodexRefreshedFirst` 在 9 包并发的高负载下红过一次（`its refresh refused, the account isn't marked`），单跑 50 次、`-race -count=5`、整包重跑均绿，未定位（批次 14 观察到，与其改动路径无关）。
- 包级 `http.Client` 变量若在初始化时读 `http.DefaultClient.Transport` 会得到 nil（`netproxy.Install` 在运行时才调用），等于直连全局代理而不经 Dispatch；批次 14 修的两处正是此因；修后 AST 扫描全仓库包级变量，已无此写法。直接 `&http.Transport{Proxy: netproxy.Func}` 从零构造的三处（`gateway/draw_workbuddy.go`、`gateway/upstream_transport.go`、`otlp/otel.go`）不在守卫范围。


- `$TMPDIR` 下 `owl-test-home-*` 空目录残留（最早 11-26），早于本轮。
- 本机 testenv 沙箱 PATH 无 bun，gateway 依赖 Bun 的插件测试在本机跳过。
- #53：本地全量的 62s 插件宿主启动超时，根因是 macOS 的 `syspolicyd` 在扫描 Mach-O 签名时崩溃（11-23 以来 10 份崩溃报告），与 owl 无关，不改代码，证据在 issue 上。
- 批次 40 留下的一点已处理：用户的 9 次请求恰好都在 300s 被取消。读本机 Claude Code 2.1.332 确认：它对网关的流有一个看门狗，`max(CLAUDE_STREAM_IDLE_TIMEOUT_MS, 300000)`，只在收到 SSE 事件时重置，`: keepalive` 注释不算。这和 Codex 是同一种情况，而 `tooQuiet` 原来只认 Responses。`9333aef81` 让它也覆盖 Claude Code 的 Messages 流（用 `claudeCodeAsks` 识别，其他 Messages 客户端不变）。19:05 那次撑到 442s 的原因仍不清楚。
- #54：gui 的 `TestAppReplacesItsOlderGatewayOnceIdle`、`TestGatewayFixQuitsOnlyAOwl` 在多包并行时红（假 owl 启动前就退出），单跑和 `-p 1` 都绿；疑似 `freePort` 释放后端口被别的包占用，假 owl 的输出被丢弃，所以看不到原因。
- #27：Linux WebKit 的 click-scroll 偶发红。`12c7deed0` 让滚轮在回滚落定后再发、移动窗口 2s→5s、失败信息记录视图是否动过；本机双引擎 12/12 通过，但未在 ubuntu WebKit 上复现，issue 保持开放，下次红时据此定位。

## 待确认（需要用户决定）

无。2026-11-30 用户授权"自行决定，给最优方案"，原四项已按 [ADR 0006](decisions/0006-upstream-first.md)（上游优先）定案：

| 项 | 决定 | 依据 |
| --- | --- | --- |
| P3 拆 gateway 契约包 | 不做 | 分层方向已强制且无违规；只改善粒度，约 85 个文件的同步冲突每次都付 |
| P8 计数格式 | 做（批次 38） | 5 处计数无视用户的"中文单位"设置，用户可见缺陷；`ctxShort`（上下文窗口规格）按惯例保留 K/M |
| P20 i18n 按语言拆分 | 不做 | 实测 V8 编译 4.9ms、执行 0.7ms，本地内嵌资源；该文件 11 月改了 17 次 |
| P44 站点 worker 测试 | 不改 | 本 fork 不部署该 worker，test.yml 已有意排除；改动只会与上游冲突 |

## 不做的（及理由）

- P11 localStorage：逐处核对 app.js 与各插件脚本，所有读写都在 try 块内（WebKit 隐私模式、配额满时抛异常也不中断页面），app.js 已有 `kept`/`keep`；剩下的只是样板差异，迁移约 100 处跨插件脚本的写法会加大 upstream backport 冲突，无缺陷可修。
- P24 前端 `|| 默认值` 兜底：后端 `settings.normal()` 读时已补齐，本机路径上兜底是死代码；但页面也连远端或面板模式的 owl（可能是不补默认的旧版本），兜底保护这一契约，删除收益极小。
- 日志与可观测性复查（批次 23 后）：非测试代码无第二套日志器（无 slog/zap/logrus/`log.New`），直写 stderr 只在 cli（命令输出）、testenv、claudetui、update 的命令行路径。
- 字符串截断 helper（约 15 份：clip、trunc、firstRunes、hubCut…）：都按字符截断、无缺陷，但"省略号是否计入长度""是否折叠空白""是否在词边界截断""按显示宽度"各异，合并是为形式统一合并语义不同的概念。
- 缓存调研的已确认项：没有任何包绕过 settings/provider 直接读并解析 `settings.json`、`providers.json`、`logins.json`；包级 `sync.OnceValue` 无读设置后永不失效的情况。

- P30 文件状态戳 helper（provider/hold.go、gateway/tls.go、agent/codex.go、agent/statstamp_*.go、omarchy）：各 5–8 行，"文件不在"各自表示为零值、`size:-1`、`ok` 标志或略去，比较语义依赖这一点；agent 的是逐平台 syscall 版，为不在堆上造 FileInfo（每次 drift 询问对每个桌面应用调用）。合并后每处仍要适配，删除测试不通过（复杂度不消失），还会增加 6 个包的 upstream backport 冲突。
- 按行数拆 `gateway`、`provider`：它们对外接口窄，拆分只会产生浅模块与转发层；只在出现
  可独立的职责+调用方+测试时拆。
- 日志统一：标准库 `log` 已由 `applog` 接到同一出口，没有并行的日志体系。
