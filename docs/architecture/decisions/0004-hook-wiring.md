# ADR 0004：跨包钩子由供应方包的 init 注册

日期：2026-11-29　状态：采纳（批次 12，`f602bd264`）

## 背景

低层包通过包级函数变量调用高层逻辑（依赖反转），例如 `provider.StandIn` 由 agent 实现。
接线位置有两种并存：供应方包 `init()` 里赋值（57 处/28 文件），以及入口 `cli.run()` 等处
显式赋值（43 处/9 文件）。

## 决定

- 纯实现钩子由**供应方包的 `init()`** 注册，与 `database/sql` 驱动自注册同理。
- 入口只保留取决于运行期或构建期的值：`Version`、命令行、S3 配置、窗口/面板钩子等，
  列在 `testenv.wiringAllowed` 并写理由。
- 守卫：`testenv.wiringHere`（每个包的测试运行里检查）与根包 `TestWiringIsInInitOrListed`
  （全树、白名单防腐）；`TestLowerPackageHooksAreWired` 断言真实二进制里 13 个钩子非 nil。

## 考虑过的方案

全部改为入口显式接线：一处可见全部接线，但依赖方向不允许（gateway 不能导入 agent/library，
provider 不能导入 access/usage），且要导出约 20 个未导出实现并为每个测试二进制接线。

## 后果

导入供应方包即完成接线；早返回的命令（statusline、mcp helper）现在也带着纯钩子，均为
函数指针，不启动服务。
