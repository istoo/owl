# ADR 0007：owl 独立于上游，取代 ADR 0006

日期：2026-12-03　状态：采纳（用户决定，2026-12-03："现在这个系统改名叫 owl，完全是自己的程序了，和上游完全隔离开"）

## 背景

[ADR 0006](0006-upstream-first.md) 的前提是 owl 持续同步 yetone/magpie：在上游拥有的代码里，只改善形态的重构
（拆包、改加载方式、纯搬迁）收益一次性，同步冲突的代价每次同步都付，所以不做。用户决定 owl 与上游完全隔离：
不再同步上游提交，也不向上游报告缺陷或提交修改。这个前提不再成立。

## 决定

1. ADR 0006 作废。所有代码都是 owl 自己的；重构按收益与风险评估，"会与上游冲突"不再是理由。
2. 不向 yetone/magpie 提 issue、PR 或任何外发内容。
3. 因 ADR 0006 搁置的项重新评估（任务池同步更新）：
   - P3 阶段 A：地址与凭据契约（`URL` `Token` `TokenFor` `Port` `Version` `AgentPath` `AgentURL` `CodexPath`
     `SavedURL` `DefaultAddr`）移出 gateway，成为低层契约包。agent（104 个文件）与 library（26 个）里大多数
     对 gateway 的导入只为这几个名字。重新开放。
   - P3 阶段 D：MCP hub 契约（`Hub*`、`ToolsMCPOne`、`RouterHeader` 等，library 用）移入第 0 层包。重新开放，排在 A 之后。
   - P20 i18n 按语言拆分：实测解析成本仅几毫秒，收益主要是 1.6MB 多余字节；重新开放但优先级低。
   - 家目录读取 157 处、P11 localStorage 写法、P30 文件状态戳：原先"不做"的理由之一是同步冲突；
     其余理由（语义各异、无缺陷）仍在，维持不做，除非新证据表明有缺陷。
   - P44 站点 worker 测试：owl 不部署该 worker，维持不改。
4. 仓库里的同步机制（`UPSTREAM` 文件、`scripts/upstream-sync/`、git remote `upstream`）已删除（2026-12-04，用户："继续，把未做完的工作做完"）。
   不再同步，这些只会让人以为还要合并上游。同步时记下的"兼容边界"仍然有效，搬到下面一节。

## 兼容边界：保留上游拼写的名字

这些名字属于社区插件与已有安装，不是 owl 自己的名字，不改成 owl：

| 名字 | 是什么 |
| --- | --- |
| `@magpie-community/...` | 社区插件的 npm scope |
| `magpie-community/...` | 社区插件仓库 |
| `X-Magpie-*`、`x-magpie-*` | 网关请求头 |
| `json:"magpie"`、JSON 里的 `"magpie":` 键，插件代码里的 `?.magpie?`、`["magpie"]` | 插件 package.json 的清单键 |
| `magpie_label` `magpie_by` `magpie_price` `magpie_via` `magpie_cache_unknown` `magpie_deferred` | 目录与网关读取的旧 JSON 字段 |
| `"magpie":"routing-group"` | 共享路由组的格式标记 |

owl 自己的标识是 `com.istoo.owl.*`（Info.plist、daemon）。按项目名 grep 的守卫要匹配词边界：`owl` 三个字母会出现在普通单词里（knowledge）。

## 后果

- 结构性重构的门槛回到常规：有真实调用方收益、可验证、可回退即可做。
- 上游的后续修复不再自动进入 owl；owl 的缺陷由 owl 自己的测试、CI 与用户报告发现。
