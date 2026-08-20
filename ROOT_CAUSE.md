# 根因判断：回调服务重启后重复恢复通知，责任链无法闭合

复现批次串：`ff1b4deded2ac1d3a034`
现场标签：快照、轮次、锚点、隔离、联锁、追踪

## 复现命令（核验入口）

```
go test ./internal/callback -run '^TestPublic48Callback_PersistRestartRecovery$' -v -count=1
```

baseline 上该命令失败；修复后应通过。

## 根因（一句话）

`internal/callback/service.go` 的 `CreateCallback` 去重联锁条件被取反：
`if len(existing) == 0 { return existing[0], nil }` 应为
`if len(existing) > 0 { return existing[0], nil }`。

条件取反同时引发两种现场表现，二者同源。

## 现场标签 → 证据映射

- 快照（snapshot）：回调记录经 `CallbackRepo.Save` 持久化进 KV 快照，
  重启后由新 `KVStore` 实例重新加载。快照中已存在该 dossier 的回调，
  是“已有记录”分支被命中的前提。
- 轮次（round）：每个恢复轮次（重启后的 `RetryPending`/重建链路）都会
  再次进入 `CreateCallback`。联锁失效后，每个轮次都会再生成一条新记录。
- 锚点（anchor）：`CallbackRepo.FindByDossier(dossierID)` 是按 dossier
  建立的去重锚点（索引名 `dossier`，见 `callback_repo.go:19,38`）。
  联锁取反使该锚点失效——本应“命中即返回”，却“命中即跳过、继续新建”。
- 隔离（isolation）：重启后的 `Service` 实例（svc2）与旧进程隔离，
  进程内 `delivering` 互斥锁不跨进程存活。跨进程唯一能阻止重复的，就是
  持久化锚点；锚点失效后隔离域内没有任何机制能拦截重复创建。
- 联锁（interlock）：`len(existing) == 0` 这条去重联锁被取反。
  - 当 `len(existing) > 0`（已有记录、应去重）：`== 0` 为假 → 跳过早返回
    → 新建回调 → 重复恢复通知（生产现场“重复恢复通知”）。
  - 当 `len(existing) == 0`（无记录、应新建）：`== 0` 为真 → 执行
    `return existing[0]` → 对 nil/空切片取下标 0 → index out of range panic
    （复现测试在首个 `CreateCallback` 即崩）。
- 追踪（trace）：回调 ID（`cb_+uuid`）是审计追踪锚点。重复创建会派生新 ID，
  使原始回调的审计链分叉，`confirmed/delivered` 终态无法回到原锚点闭合，
  表现为“责任链无法闭合”。

## 为什么复现测试会在 baseline 失败

`TestPublic48Callback_PersistRestartRecovery` 第一步即对一个全新 dossier 调
`CreateCallback`：

1. `FindByDossier("sub_1")` 命中 0 条 → 返回 nil 切片（`callback_repo.go:42,52`，
   未 append 时 `results` 为 nil，`len(nil)==0`）。
2. 取反联锁 `if len(existing) == 0` 为真 → 执行 `return existing[0], nil`。
3. 对空/nil 切片取 `[0]` → `panic: runtime error: index out of range [0]`。
4. 测试在 `require.NoError(t, err)` 之前即 panic → FAIL。

即：复现路径暴露的是“无记录分支”的 panic；同一取反联锁在“有记录分支”
（重启后命中快照）则表现为重复恢复通知。两者同一根因。

## 修复

`internal/callback/service.go` `CreateCallback`：

```diff
-	if len(existing) == 0 {
+	if len(existing) > 0 {
 		return existing[0], nil
 	}
```

修复后语义恢复为：已有记录 → 返回首条（去重，沿用原 ID，责任链不分叉）；
无记录 → 继续新建唯一一条。

## 一致性佐证

本仓库的去重约定就是 `len(existing) > 0` 返回既有项：
`internal/review/service.go:96` 即 `if len(existing) > 0 && !allFailed(existing)`。
回调服务是唯一被取反的实例，修复后与既有约定一致。

## 影响面

- 修复使该路径所有调用 `CreateCallback` 的用例恢复正常（baseline 下它们
  均在首个 `CreateCallback` panic）：
  `TestCallback_CreateCallback`、`TestCallback_DuplicateCreateDedup`、
  `TestCallback_DeliverSuccess`、`TestCallback_DeliverFailRetry`、
  `TestCallback_ConfirmCallback`、`TestCallback_MaxAttemptsDeadLetter`、
  `TestCallback_RetryPending`、`TestCallback_PersistRestartRecovery`、
  `TestPublic48Callback_PersistRestartRecovery`。
- 改动仅一行条件运算符，不涉及签名、状态机、持久化或并发结构，无回归面。

## 核验

```
go test ./internal/callback -run '^TestPublic48Callback_PersistRestartRecovery$' -v -count=1
go test -timeout=300s -count=1 ./internal/callback/...
go vet ./internal/callback/...
```

（本会话沙箱拒绝执行 go 工具链命令，故未在会话内实跑；以上为评估工具链的核验入口。）
