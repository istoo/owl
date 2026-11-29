# ADR 0002：整体替换文件的两个标准实现

日期：2026-11-29　状态：采纳（批次 1，`843a23973`、`ad210f5cd`）

## 背景

扫描发现约 70 个函数在同一函数体里手写"写临时文件 + `os.Rename`"。很多用固定临时名
（`path+".tmp"`、`".owl-tmp"`）：网关与 GUI 两个进程同时写同一个文件时会互相覆盖对方的
临时文件；多数不 fsync，Windows 掉电后文件可能整段为零（#1505 的 logins.json 就是这样）；
失败时残留的临时文件也没人清。

## 决定

只保留两个标准实现，语义不同，不合并：

- `steady.WriteFile(path, b, perm)`：owl 自己的状态与缓存。唯一临时名、fsync、
  `steady.Rename`（Windows 上等占用者放手）、失败删临时文件、成功后清理陈旧临时文件。
- `edit.WriteAtomic` / `edit.WriteAtomicMode`：别的应用的配置文件。保留模式、跟随符号链接、
  硬链接就地写、保留 BOM、内容相同不写。

44 个函数迁到 `steady.WriteFile`。`internal/steady` 的 `TestNoHandRolledAtomicWrite`
用 AST 检查全仓库，同一函数里同时出现 (`os.WriteFile`|`os.CreateTemp`|`ioutil.TempFile`) 与
(`os.Rename`|`steady.Rename`) 就失败，除非在 `handWritten` 白名单里写明理由；白名单条目
若已不存在也失败。

`TestNoPlainWholeFileWrite` 是同一个 AST 检查的另一半：非测试代码里每个 `os.WriteFile`
都必须在一个带理由的 `plainWrites` 白名单里（键为"包.函数"，条目不存在也失败）。原地覆盖
已有文件不在这个名单里——owl 自己的走 `steady.WriteFile`，别的应用的配置走
`edit.WriteAtomic`；名单只剩新文件、安装流程管理的可执行文件与脚本、无人读取的备份副本和
测试辅助。

## 白名单里的类别（26 条）

- 标准实现自身（`edit.writeAtomic`、`steady`）。
- 替换可执行文件或整个目录，带占用中失败与回滚语义（update、rtk 升级、plugin dist）。
- 流式写，字节不整块进内存（会话缓存、用量日志、下载）。
- 写别的应用的文件但还没走 `edit`（`sessions` 改 Codex rollout 的三个函数）——任务池 P4。
- 目录里文件极多，`RemoveStaleTemps` 每次列目录会变成 O(n²)（每会话一个文件的目录、归档）。
- 请求热路径上每个新签名写一次（Gemini 签名缓存），避免加 fsync 延迟。

## 后果

- 迁移后多了 fsync，迁移点都已核对不在"每请求且无去抖"的路径上。
- 守卫只认 `os.Rename`/`steady.Rename` 字面调用，看不到包级别名（`backup/auto.go` 的
  `autoRename`、`appdir/move.go` 的 `rename`）。这两处当前写法正确，暂不扩展守卫。
- `mtls.writeFile` 现在只是转发到 `steady.WriteFile` 的薄包装（`mtls.WriteFile` 有 cli、gui、
  gateway 三个调用方）；保留它是因为调用方语义是"写证书文件"，删除收益小。
- `steady.WriteFile` 以 rename 替换，文件的只读模式挡不住它（`os.WriteFile` 会因 EACCES 失败）。
  批次 20 从 `os.WriteFile` 迁来的 owl 自有状态因此不再被只读模式锁住——与批次 1 迁移的手写
  临时+rename 一致。只读本身是契约的文件要先自己检查可写：`access.save` 对 `caller-keys.json`
  先 `OpenFile(O_WRONLY)`，失败即返回权限错误（`TestReadOnlyStoreRefusesAChange`；批次 19 曾丢掉
  这一步，第四次整合全量由 backup 的测试拦下，`0a78aebd0` 恢复）。
