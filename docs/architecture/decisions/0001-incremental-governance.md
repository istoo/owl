# ADR 0001：渐进收敛的治理方式

日期：2026-11-29　状态：采纳

## 背景

owl 由大量 agent 并行开发、评审和发布（LESSONS.md：一天上百个提交）。规范多写在
`docs/code-standards.md` 和 `LESSONS.md` 里，靠人读；被反复漏掉的规范，最后都是靠"在每个包
自己的测试运行里检查"才守住的（`testenv` 的 `eagerHere`、`TestEveryRouteIsNamedForTheCLI`）。

## 决定

1. 治理以批次推进，每批是完整闭环：迁移全部调用方、删除旧实现、加守卫，不留并存。
2. 规范优先落成机器检查，且放在改动一定会跑到的地方：`internal/testenv` 的逐包检查，或
   被守护包自己的测试。只放在根包或文档里的规则视为未强制。
3. 守卫的白名单/例外表必须写理由，且守卫要检查条目仍然存在（防止白名单腐烂）。
4. 进度与任务池在 `docs/architecture/governance.md`，结构总览在 `docs/architecture/README.md`。

## 后果

新增规范的成本是写一个 AST 或导入检查；好处是并行的 agent 不必读完所有文档也会被拦住。
