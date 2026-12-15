# TASKS 归档 — tellurion-data（2026-12）

> **本文件是 `docs/TASKS.md` 的按月历史归档，进 git、不删除**。收录范围 = 2026-12 已收口（✅）的任务原文与当时施工记录，
> **逐字搬入、未改写、未重算证据**（原文件 frontmatter 留在新台账；标题上方补 `<a id="<ID>">` 锚供索引跳转）。

> **检索方式**：按任务 ID `grep -n "<ID>" docs/archive/tasks-archive-2026-12.md`；按 commit `grep -n "<sha>" docs/archive/tasks-archive-2026-12.md`。

## 检索索引

| ID | 标题 | 收口日期 | commit / 正文所记 | 证据链接 |
|---|---|---|---|---|
| `DATA-REPOGUARD-ROOT-IDENTITY` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-REPOGUARD-ROOT-IDENTITY) |
| `DATA-SYNC-CANCEL-EQUIV` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-SYNC-CANCEL-EQUIV) |
| `DATA-INDEX-DAILY-MIGRATION` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-INDEX-DAILY-MIGRATION) |
| `DATA-WRITE-SPEC-REGISTRY` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-WRITE-SPEC-REGISTRY) |
| `DATA-READ-SPEC-REGISTRY` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-READ-SPEC-REGISTRY) |
| `DATA-OHLCV-NULLABLE-FIELDS` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-OHLCV-NULLABLE-FIELDS) |
| `DATA-SCHEMA-UNIT-GATE` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-SCHEMA-UNIT-GATE) |
| `DATA-MACRO-UNIT-ROW` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-MACRO-UNIT-ROW) |
| `DATA-CONTRACTS-PIN-V017` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-CONTRACTS-PIN-V017) |
| `DATA-V2-W1-TIMESCALE-BOOT-WIRING` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-V2-W1-TIMESCALE-BOOT-WIRING) |
| `DATA-V2-W0-PIT` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-V2-W0-PIT) |
| `DATA-V2-W1-LAKE-PARQUET` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-V2-W1-LAKE-PARQUET) |
| `DATA-LISTING-WINDOWS` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-LISTING-WINDOWS) |
| `DATA-TRANSPORT-MULTI` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-TRANSPORT-MULTI) |
| `DATA-MARKET-ACTIVITY` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-MARKET-ACTIVITY) |
| `DATA-V2-DATASET-IDENTITY-READ` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-V2-DATASET-IDENTITY-READ) |
| `DATA-M0-UNIVERSE-SPEC` | 见原文标题 | 见原文 | 见原文 | [原文](#DATA-M0-UNIVERSE-SPEC) |

---

## 2026-12-16 台账瘦身归档

> 来源：2026-12-16 台账瘦身（docs-governance）。本批只改台账，零业务代码、零 DDL、不改 contracts；
> 以下条目与 `#### 2026-11-30 v2.0 门禁` / `#### 2026-11-13 五角审查` 分节自 `docs/TASKS.md` 逐字搬运。

<a id="DATA-SYNC-CANCEL-EQUIV"></a>

### DATA-SYNC-CANCEL-EQUIV · 承接 `CORE-SYNC-MIGRATE-TO-DATA`：`pkg/sync` 语义书面评估 + 取消在飞作业 [P1] ✅ 2026-12-16

- **① 背景与依据**：core 的 `CORE-SYNC-MIGRATE-TO-DATA` 要求**先由本仓书面评估** `internal/sync` 是否完整覆盖 core `pkg/sync` 的语义（重点 `SetRunningCanceller`），覆盖则 core 删包、未覆盖则先在本仓补齐再退场。评估对象是 core `pkg/sync`（`job.go` / `queue.go` / `worker.go` / `scheduler.go` / `types`，约 1,692 行）与本仓 `internal/sync`（`job.go` / `store.go` / `pg_store.go` / `worker.go` / `cron.go` / `runner.go`）。取证前提：core 侧 `pkg/sync` **零生产导入者**（唯一入口 `cmd/data` 已于 2026-11-08 随 `SVC-CORE-DATA-RETIRE` 删除），仍挂在 `internal/repoguard/package_wiring_test.go` 的 `unwiredPackages`（到期 2027-06-30）。
- **② 评估结论：不覆盖（2 条真缺口）**。逐项对照（core 语义 → 本仓实现 → 判定）：

  | # | core `pkg/sync` 语义 | 本仓 `internal/sync` | 判定 |
  |---|---|---|---|
  | 1 | `JobService.CancelJob` 对 **pending 与 running** 都生效：先按条件写把行结算成 `cancelled`，再打断执行体 | 改造前 `pgStore.CancelJob` 的 SQL 是 `WHERE status = 'pending'`，running 直接 `ErrJobNotCancellable`（HTTP 409） | **缺口 ①（已补）**：running 作业**完全无法取消**，用户按取消得到 409 而执行体照跑 |
  | 2 | `SetRunningCanceller` + `WorkerPool.Cancel/RunningCount`：进程内 job ID → cancel func 的在飞句柄表，取消真的打到那个 goroutine | 改造前无任何进程内句柄：worker 的 per-job ctx 不外露，取消只能改行 | **缺口 ②（已补）**：只改行 ≠ 停住执行体（AUD-49 的第一层） |
  | 3 | `jobProgressReporter`：执行中每 1s 节流上报 `processed/total/failed`，条件写 `running` | 只在终态由 `FinishJob` 从 `result` 折出 `total/processed/failed`；运行中三列恒为 0 | 差异（未补，见 ④） |
  | 4 | `Queue.Dequeue`：list 后条件 claim，`from=pending` 落空则跳过 | `ClaimJob` 单条 `UPDATE … WHERE id=(SELECT … FOR UPDATE SKIP LOCKED)` 原子领取 | 覆盖（更强：无 list→claim 窗口） |
  | 5 | `CompleteJob/FailJob/RetryLater` 只在 `running` 上写得进 | `FinishJob` 持有权校验（`worker_id` 匹配且仍 `running`），否则 `ErrLeaseLost` | 覆盖（更强：多进程下不会两份终态） |
  | 6 | `CleanupStaleRunning` 在 `WorkerPool.Start` 把遗留 `running` 一律改 `failed`（AUD-50） | `ReapExpired`（reaper 30s + 租约 60s）：重试预算未尽 ⇒ 回 `pending` 且 `retry_count+1`，用尽 ⇒ `failed`；启动期不需要额外修复 | 等价（口径差异：core 一律 failed，本仓走重试预算；本仓更细） |
  | 7 | `WorkerPool.Stop`：取消在跑作业、行留在 `running` 交下次启动收敛 | `Worker.Run` 停机走 `ReleaseJob`：预算未尽 ⇒ `pending`，用尽 ⇒ `failed` | 等价（本仓不留悬挂 running） |
  | 8 | 无租约、无心跳 | 租约 60s / 心跳 20s / 回收 30s（`DefaultLease` 等写死） | 本仓多出的一层，不是缺口 |
  | 9 | `Scheduler`：robfig/cron 内存表，接受 5 段与 6 段（秒级） | 自写 5 段解析 + 30s 扫 `next_run_at <= now` | 覆盖（差异：6 段秒级拒收，见 ④） |
  | 10 | 排程 CRUD + `RunScheduleNow` + `Stats` | `ScheduleStore` 全量 + `POST /api/sync/schedules/{id}/run` + `GET …/scheduler/stats` | 覆盖 |
  | 11 | `SetPendingNotifier` + `WaitForJob`：进程内唤醒空闲 worker | worker 每 2s 轮询 `ClaimJob` | 等价（延迟差异，不影响正确性） |
  | 12 | `RetryLater` 指数退避 `2^n×5s` 写 `scheduled_at` | `ReleaseJob` / `ReapExpired` 置 `scheduled_at = NOW()`（立即可领）；`RetryJob` 不设 `scheduled_at` | 差异（未补，见 ④） |
  | 13 | `ParseJobParams`：15 个 `JobType` 常量 + 类型化 params | `job_type` = data_type（`FetchRequestFromParams` + `ValidateJobScope`），参考数据腿四个保留字面值 | 覆盖（形状不同：本仓不以 core 的 15 个常量为准，见 `docs/api-schema.md` §4） |

- **③ 本单补齐的两条缺口（代码）**：
  - `internal/sync/running.go`（新）：`RunningRegistry` = 进程内 job ID → 取消句柄表，`Register/Unregister` 用句柄指针身份校验（重试后同一 ID 换新句柄，旧一轮的注销不得摘掉新一轮的），`Cancel` 返回「本进程是否真的找到在飞执行体」——`false` 对 pending 作业与上一进程遗留的 running 行都是正常答案（等价 core `WorkerPool.Cancel`）。
  - `internal/sync/worker.go`：`runOne` 在 `Runner.Execute` 之前登记句柄、结束后按身份注销；新增 `Worker.Cancel`；新增第四出口——**执行被本进程取消时一律不写终态**（行已由取消端点结算成 `cancelled`，再写 `failed` 就是把用户的主动停止记成数据源故障）。取消/停机/租约丢失三条出口互不重叠：`lost`（租约）→ 停机（父 ctx）→ 取消（本进程）。
  - `internal/sync/pg_store.go`：`CancelJob` 放开 running——先 `GetJob` 判状态（已终态 ⇒ `ErrJobNotCancellable`），再条件写 `WHERE status IN ('pending','running')` 并清 `worker_id` / `lease_until`（原 worker 的终态写与心跳从此 `ErrLeaseLost`，终态不可能被复活），最后 `wasRunning` 时调 canceller。**顺序是先结算行、再打断**（反过来的话作业可能在窗口里正常跑完，取消接口却回假失败）。
  - `internal/sync/store.go`：`JobStore.CancelJob` 文档改成 pending/running；`FullStore` 增 `SetRunningCanceller`（编译期强制「拿到完整存储面就必须能接线取消」）。
  - `cmd/dataservice/main.go`：`worker.Running = syncjob.NewRunningRegistry()` + `queue.SetRunningCanceller(worker.Cancel)`，一行不能漏（`TestComposeRootWiresTheWriteFace` 已把这两行钉进装配断言）。
- **④ 未补齐的差异（逐条判定「不阻断本次退场」）**：
  - **运行中进度上报**（#3）：本仓 `GET /api/sync/jobs/{id}/progress` 的 SSE 是读行，行在三列上运行中恒 0，UI 的进度条要到终态才有值。判定**不阻断**：这是 core（2026-11-08 起零生产入口、从未在现网跑的）比本仓多出的能力，不是本仓相对现网的回退；补齐要新增一条执行中写路径（谁写、写多频、与持有权校验怎么共存），属另一张单。
  - **重试退避**（#12）：本仓失败/回收后立即可领，没有 `2^n×5s`。判定**不阻断**：租约 + reaper 已保证「不会并发跑同一条」，退避只影响上游压力节奏；真要加就在 `ReleaseJob`/`ReapExpired` 的 `scheduled_at` 上算，属参数口径调整。
  - **6 段 cron**（#9）：秒级表达式本仓拒收（400）。判定**不阻断**：扫描周期 30s，秒级排程在本仓模型里没有意义，拒收比静默按 5 段解释安全。
- **⑤ 判据与证据**：`internal/sync/cancel_test.go` 四条——`TestRunningRegistry_CancelOnlyHitsRegisteredHandle`（nil 注册表 / 未登记 / 已登记三态）、`TestRunningRegistry_StaleUnregisterKeepsTheNewHandle`（重试换句柄）、`TestWorker_CancelStopsExecutionAndWritesNoTerminalState`（执行体真的停 + 不写终态 + 注销句柄）、`TestPGStoreCancelJobSettlesRowAndSignalsOnlyWhenRunning`（pending 不调 canceller / running 调且清 worker+lease / 原 worker 的 `FinishJob`+`HeartbeatJob` 双 `ErrLeaseLost` / 重复取消与已终态 409 语义 / 不存在 404 语义）；`TestWorker_CancelWithoutRegistryIsFalse`（未接线不 panic）。`go build ./...` / `go vet ./...` / `go test ./internal/sync/... ./internal/httpapi/... ./cmd/dataservice/... -count=1` 全绿。
- **⑥ 边界与残留（如实）**：**PG 腿本地未执行**——本机无 PG，`TestPGStoreCancelJobSettlesRowAndSignalsOnlyWhenRunning` 按设计 SKIP（`DATA_TEST_DSN` 未设），SQL 的列类型/条件写在 CI 的 `postgres:16` service 上才会真跑。**core 侧删包不在本仓**（同一迁移单的 core 腿：删 `pkg/sync` 与用例、收口 `unwiredPackages` 与 `recovery_wiring_test.go` 的 `pkg/sync` 条目）。本仓不承接 core 的 `JobType` 15 常量清单与 `ParseJobParams` 类型化参数形状（本仓 `job_type` = data_type）。

<a id="DATA-INDEX-DAILY-MIGRATION"></a>

### DATA-INDEX-DAILY-MIGRATION · `market.index_daily` 迁入本仓：DDL / connector / 写者 / 读面接管 [P1] ✅ 2026-12-13

- **① 背景与依据**：`market.index_daily` 历史上归 core（裁决 ⑰，DDL 在 core Migration 057）；但 core 自 `pkg/data` 退役（2026-11-08）后已无数据 connector，这张表在真库 0 行、core `GET /api/market/index` 恒空。本仓作为数据面唯一入口接管：把已经失去写入能力的这张表连同取数 / 写入 / 读面一并落到本仓。
- **② 落点**：`internal/schema/market.go`（DDL，复刻 core Migration 057 形状：`id BIGSERIAL` 主键 + `UNIQUE (code, trade_date)`，`close`/`volume`/`source`/`as_of` NOT NULL，其余可空）+ `internal/schema/schema.go`（`TableNames()` 登记 35 → 36）+ `internal/schema/visible_at.go`（B 集：`as_of` 锚点、无 `visible_at`）；`internal/transport/tushare/index_daily.go`（`FetchIndexDaily`：`vol` 手 → 股 ×100 round、`amount` 千元 → CNY ×1000 不 round，缺失 NULL ≠ 0）；`internal/sync/reference.go`（`JobTypeIndexDaily = "index_daily"` + `syncIndexDaily`：参数 `index_code`（别名 `ts_code` / `symbol`）+ `start_date` / `end_date` 交易日区间、跨度 ≤ 400 天）；`internal/store/reference_write.go`（`UpsertIndexDaily`）；`internal/store/declared_builtin.go`（`BuiltinReadSpecs` → `GET /declared/index_daily`，`trade_date` 区间 + `as_of` PIT + `dropped_by_pit`）。
- **③ 判据**：DDL 与 core Migration 057 形状逐项一致（`internal/schema/schema_test.go` 的 `TableNames()` ↔ 建表对账）；2026-12-13 首灌 000300.SH / 000001.SH / 399006.SZ 各 133 根日线（2026-06-01..2026-12-11），与 tushare `index_daily` 逐值对账一致；core `GET /api/market/index` 用本地 SQL 读同一张表，现为非空。
- **④ 裁决/口径**：`index_daily` 是 B 集（`as_of` 锚点、无 `visible_at`），点位管线被 `writeExcludedTypes` 拒收，只能走参考数据腿；`volume` / `turnover` 单位与 qfq 腿同口径（股 / CNY），缺失 ≠ 0（NULL ≠ 0，禁 `COALESCE` 折 0）。
- **⑤ 证据**：真库灌入 3 指数各 133 根后逐值与 tushare 对账 0 diff；`internal/schema.TableNames()` 实测 36 张（`market` 32 + `ingest` 4）。
- **⑥ 边界与残留（如实）**：**未做（跨仓另立 task）**——core 侧仍保留自有 Migration 057 DDL、`pkg/storage/index_daily.go` 的 `SaveIndexDailyBatch` 写函数与 `internal/repoguard` 的 ⑰ 例外守卫；撤销裁决 ⑰ 需在 `tellurion-docs` 记一条 ODR。**重开 / 依赖条件**：core 侧收尾单须与本单口径一致（表形状不变、core 改读同一张 `market.index_daily`），撤销 ODR 落地裁决 ⑰ 才正式失效；在那之前 core 的旧 DDL / 写函数是「尚未删除」而非「不存在」，两套 DDL 形状须保持一致（复刻 057 形状即对齐手段）。**不做的后果**：`market.index_daily` 继续 0 行、core 指数读面恒空，指数相关研究没有数据。**污染面**：本仓只动 `internal/schema` / `transport` / `sync` / `store` 与文档，不碰 core。

<a id="DATA-WRITE-SPEC-REGISTRY"></a>

### DATA-WRITE-SPEC-REGISTRY · 写面形状注册化：新 data_type 不再改 `store.writeSpecs` [P0] ✅ 2026-12-01

- **① 背景与依据**：ADR-0016 第二栏第 1 条。`internal/store/write.go` 的 `writeSpecs` 把 `data_type → 表 / 列 / PK / 数值列` 写死在核心，新数据类型只能改核心（报 `ErrUnmappedDataType`）。
- **② 落点**：`internal/ingest/writespec.go`（`WriteSpec` 声明类型 + `validate` 结构校验 + `Registry.WriteSpecs`）、`internal/ingest/module.go`（`SourceModule.WriteSpecs` 字段与 `attachWriteSpecs`：表必须由 `internal/schema` 登记且在 A 集、不许抢内置类型、不许两模块声明同一类型）、`internal/store/writespec.go`（`Writer.SetWriteSpecs` + `ValidateWriteSpecs` 启动期带库校验：表 / 列 / 类型）、`internal/store/write.go`（`specFor` 在内置映射之后查声明，未声明仍 `ErrUnmappedDataType`）、`internal/assembly/assembly.go`（`Pipeline` 把声明交给写面，`WriteSpecs` 导出供启动期校验）、`cmd/dataservice/main.go`（DDL 就绪即校验；降级启动由 `retrySchema` 重放成功后补做，不过不翻就绪）。
- **③ 判据**：`TestAcceptance_DeclaredNewDataTypeWritesThrough`（声明后必须能写入，行真的落在声明表里）、`TestAcceptance_UndeclaredNewDataTypeStillRejected`（只登记不声明仍 `ErrUnmappedDataType`）、`TestAcceptance_WriteSpecDatabaseValidationRejectsDrift`（表不存在 / 列不存在 / 数值列类型不对 / 日期列类型不对四种都拒）、`internal/ingest` 的 `TestWriteSpec_*`（表未登记、PK 不在列里、列重复、Numeric 与 DateColumns 重叠、无 PK）与 `TestAttachWriteSpecs_*`（抢内置类型、跨模块重复声明、只发布声明了的模块）。
- **④ 裁决/口径**：写面**形状**可注册，**建表权不下放**——DDL 仍归 `internal/schema`，模块只能声明「写哪张已登记的表、哪些列」；「未声明」不等于「放行」。
- **⑤ 证据**：真库腿（15433 测试库临时 schema，跑完 DROP）六条 `TestAcceptance_*` 全绿；全量 `go test ./...` 绿、覆盖率 69.5%（门 54%）。破坏验证三条均实测转红后逐字节还原：写面改回不看声明 → 声明用例红；去掉挂载期校验 → 三条校验用例红；把「未声明」改成默认放行 → 反向用例红。
- **⑥ 边界与残留**：新 data_type 仍需先在 `internal/schema` 加 DDL（有意的边界）。**不做的后果**（立单时的理由，已消解）：接新数据类型永远要先改本仓核心，且每加一类型就往 `write.go` 手抄一份列清单，漂移只能靠人看。

<a id="DATA-READ-SPEC-REGISTRY"></a>

### DATA-READ-SPEC-REGISTRY · 读面形状声明化（新 data_type 只登记+声明就能读） [P1] ✅ 2026-12-01

- **① 背景与依据**：ADR-0016 第 6 条（本轮补）。写面已经做到「登记 + 声明写面形状」即可接入（`DATA-WRITE-SPEC-REGISTRY`），但读面只认规范层 OHLCV：`legacy_read.go` → `store.ReadBars` 把表名 `ohlcv_daily_qfq` 与列名写死在 SQL 里，`internal/serving` 同理。结果就是新 data_type **进得来、读不出去**。
- **② 落点**：`internal/ingest/readspec.go`（`ReadSpec{DataType, TimeColumn, VisibleColumn, Omit}` + 挂载期 `attachReadSpecs`：必须存在同名 WriteSpec、两列在写面列集内、Omit ⊆ 列集且不得排除这两列、同一 data_type 不许两模块声明）；`internal/ingest/module.go`（`SourceModule.ReadSpecs`，在写面声明之后挂）；`internal/store/declaredread.go`（`DeclaredReader`：按声明拼 SQL，逐列点名、不 `SELECT *`、**不 `COALESCE`**、PIT 只按锚点列筛并把被挡行数单独计数）；`internal/serving/declared.go`（端口 + `ErrDataTypeNotDeclared`）；`internal/httpapi/declared_read.go`（`GET /declared/{data_type}`，只能选 data_type 与时间窗，不能指定表/列）+ `server.go` 路由与 404 映射 + `policy.go` 授权表；`internal/assembly/assembly.go`（`ReadSpecs`：列集从 WriteSpec 派生、去 Omit、排序键 = PK）；`cmd/dataservice/main.go`（接线，声明坏了拒绝启动）。
- **③ 判据**：① 真库 `TestAcceptance_DeclaredReadFaceServesNewDataType`（探针模块只有登记 + 两条声明）：新类型读到 2 行、列集与写面一致、未披露列是 `nil`/`null`（不是 0）、`as_of` 早于锚点 ⇒ 0 行且 `dropped_by_pit=2`、`as_of` 零值拒、未声明类型 `ErrDataTypeNotDeclared` + HTTP 404；② `TestReadSpec_Validation`（十类不自洽声明各自拒）+ `TestAttachReadSpecs_RejectsDuplicateClaim`；③ `TestRouteTableEqualsServedPolicy` 把新路由纳入受管面清单。
- **④ 裁决/口径**：读面**只透传、不解释**：不解释单位/复权/频率，不做重采样、不跨表联查。这些仍属 `internal/serving` 的代码职责，见 ADR-0016 第 6 条「仍然是缺口的」。**不给读面造万能端点**：请求不能指定表或列；没有声明的 data_type 一律 404（而非 200 空数组，也不猜）。
- **⑤ 证据**：`DATABASE_URL=…:15433/v04_hypertable_test` 下 `go test ./... -count=1` 全绿（总覆盖 69.0%，门 54%）。破坏验证在**独立 worktree**，三条均实测转红后还原：（a）把探针的 `ReadSpecs` 改成 `nil` ⇒ 用例红在「只有声明了读面形状的 data_type 才可读」（`DeclaredDataTypes` 空）；（b）读面把 NULL 折 0（等价于 `COALESCE(…, 0)`）⇒ 红在「第二天未披露 ⇒ nil（不是 0）」拿到 `0`；（c）读面 SQL 的 PIT 条件失效 ⇒ 红在「as_of 早于可见时刻 ⇒ 一行都不可见」，实际漏出 2 行。
- **⑥ 边界与残留 / 不做的后果**：声明覆盖不到「周期桶聚合 / 公告日 PIT / 多表联查」——这些**仍必须改 `internal/serving`**；新类型要进回测（`market.OHLCV` 形状）也仍要加映射，`/declared` 给的是原始行。**不做的后果**：新数据源的数据能落库、能在 psql 里查到，但产品侧一条读路径都没有——验收时会被误判成「源没数据」，实际是读面没有承载位。

<a id="DATA-OHLCV-NULLABLE-FIELDS"></a>

### DATA-OHLCV-NULLABLE-FIELDS · 契约 `OHLCV.Turnover` / `TradeDays` 改可缺失（写面 NULL 读面读不出） [P0] ✅ 2026-12-01



- **① 背景与依据**：ADR-0016 第二栏第 2 条。`market.ohlcv_daily_qfq` 的 `turnover` / `trade_days` 允许 NULL，写面缺列即写 NULL，但契约 `market.OHLCV` 里它们是值类型，`store.ReadBars` 扫到 NULL 直接报错。旧判据 `TestAcceptance_UndisclosedTurnoverLandsAsNullAndTheReadFaceRejectsIt` 把「读面报错」钉成事实——本条要把它反过来。
- **② 落点**：`tellurion-contracts` `v0.20.0`（`market.OHLCV.Turnover *float64`、`TradeDays *int`，`omitempty`；判据 `TestOHLCV_NilTurnoverIsNotZero`）；本仓 `go.mod` 升 pin；`internal/store/bars.go`（两条读面 SQL 直接扫进指针，NULL → `nil`，**不加** `COALESCE`）；`internal/transport/tushare/stocks.go`（成交额空格子 ⇒ `nil`，`trade_days` 保持 `nil` 而非 0）；`internal/ingest/tushare_adapter.go`（`derefOrNil` 泛型化，nil 落 NULL）；`internal/normalize/aggregate.go`（任一根子 bar 未披露 ⇒ 聚合成交额 `nil`，不累加 0；`TradeDays` 保持 nil）；`internal/lake`（`SchemaVersion` v1 → **v2**：`turnover` / `trade_days` 改 Parquet OPTIONAL，nil 与 0 的内容 hash 不同）；`internal/serving/export.go`（湖行按 nil 传播，`sameLakeRow` 先比「有没有值」）；G3 兼容读面 JSON（`omitempty` ⇒ 缺键 = 未知）。
- **③ 判据**：① 真库端到端 `TestAcceptance_UndisclosedTurnoverLandsAsNullAndReadsBackAsNil`（3 行 NULL、0 行 0；`ReadBars` 读回 5 根 bar，未披露的是 `nil`、披露的是 14000/28000 元；HTTP 报文里未披露行**缺 `turnover` 键**）；② `internal/lake` 的 `TestParquetRoundTripKeepsMissingTurnover`（缺写明后读回仍是 nil、显式 0 读回仍是非 nil 的 0、两者内容 hash 不同）；③ `TestWriteRejectsInvalidSnapshot` 增补「成交额 NaN / 负值仍要拒」；④ `internal/normalize` 聚合用例断言「子 bar 都披露才可判」。
- **④ 裁决/口径**：**禁止** `COALESCE(turnover, 0)`；**禁止**把 nil 当 0 用。缺是合法源端行为，所以「缺」必须在结果里可表达（`nil` / 缺键 / Parquet NULL），不许让整条链路失败。湖的 schema 因此升到 v2：v1 文件读面**显式拒绝**（`ErrSchemaMismatch`），不降级成「NULL 读成 0」。
- **⑤ 证据**：`DATABASE_URL=…:15433/v04_hypertable_test` 下 `go test ./... -count=1` 全绿（总覆盖 69.8%，门 54%）；contracts `v0.20.0` 已打标并推送，四条契约守卫全绿。破坏验证在**独立 worktree** 做，三条均实测转红后还原：（a）读面把两列加回 `COALESCE(turnover, 0)` ⇒ 真库用例红（「第 0/2/4 根 bar 的成交额未披露 ⇒ nil」失败，读回的是指针 0）；（b）`buildInsertArgs` 把「缺键」改成写 0 ⇒ 真库用例红（`turnover IS NULL` 从 3 变 0、`turnover = 0` 从 0 变 3）；（c）`lakeRowsForExport` 把 nil 折 0 ⇒ `TestExportParquetKeepsMissingTurnover` 红（「缺成交额必须写成 NULL」）。
- **⑥ 边界与残留 / 不做的后果**：`trade_days` 的**消费侧**语义（涨跌停新股价判定）暂未改——core 的 `PriceLimitInput.TradeDays` 仍是 `int`，nil 传进去前必须先显式判「不知道」；`market.ohlcv_minute.amount` 列本就有值，分钟读面同样按 nil 传播。**不做的后果**：任何不披露成交额 / 交易天数的源，数据能进库但读面报错；现场看到的像「读面坏了」，实际是契约表达不了「未披露」，排查方向会被带偏到存储层。

<a id="DATA-SCHEMA-UNIT-GATE"></a>

### DATA-SCHEMA-UNIT-GATE · 注册门校验 `SchemaField.Unit`：单位写错要在启动期红 [P1] ✅ 2026-12-01

- **① 背景与依据**：ADR-0016 第二栏第 3 条。`SchemaField.Unit` 只是信息字段，核心不校验；DATA-04 的根因（契约写 `share`、实存「手」，差 100 倍且无人报错）就是这条缺口的产物。
- **② 落点**：`internal/ingest/units.go`（`SchemaField.Convert` + `validateSchemaUnits`：单位枚举 / 字段规范口径白名单 / `SourceUnit`·`Scale` 自洽；三态与哨兵 `ErrUnitUndetermined` / `ErrUnitInvalid` / `ErrUnitMismatch` / `ErrUnitScaleInvalid`）、`internal/ingest/declaration.go`（`SchemaField` 增 `SourceUnit`·`Scale`，注册门接入单位校验，`Registry.UnitWarnings`）、`internal/sources/altfeed/altfeed.go`（声明 `lot→share ×100`、`thousand_yuan→yuan ×1000`，`parseRaw` 改调 `Convert`，删掉硬写常数）、`internal/ingest/xueqiu_adapter.go`（`rank` 显式声明 `count`）。
- **③ 判据**：`TestUnitGate_AcceptsCanonicalUnits`、`TestUnitGate_RejectsUndeterminedUnitWhenEnabled`（第三态：能出网必须声明）、`TestUnitGate_MarksUndeterminedForDisabledConnector`（关闸只标记待补）、`TestUnitGate_RejectsUnknownUnitValue`、`TestUnitGate_RejectsVolumeInYuan`、`TestUnitGate_RejectsScaleThatDoesNotConvert`、`TestSchemaField_ConvertFollowsDeclaredScale`、`TestUnitGate_SkipsConnectorWithoutSchema`、`TestAltfeed_VolumeFollowsDeclaredScale`（声明 250 时数据必须 ×250，硬写 ×100 会红）。
- **④ 裁决/口径**：三态各有后果——合法过；写错注册期拒；**不可判**在「能出网」时拒收（不许默认成 `share`/`yuan`），在「已关闸」时只记 `UnitWarnings` 标记待补（MootDX 即此类，接线真实源前无法实测）。`count` 是显式无量纲，留空不等于 `count`。
- **⑤ 证据**：全量 `go build` / `go vet` / `go test ./...`（含真库临时 schema 腿）绿，覆盖率 69.7%（门 54%）；破坏验证在**独立 worktree** 做，三条均实测转红：（a）去掉单位白名单 → `TestUnitGate_*` 红；（b）换算改回不读声明 → `TestAltfeed_VolumeFollowsDeclaredScale` 红；（c）把「源未声明」默认成 `share` → 第三态用例红。
- **⑥ 边界与残留 / 不做的后果**：`usd` 仍对价格/金额类放行（全球行情本就美元计价）；「入库后用量价关系反推单位」属质量门，另立单。**不做的后果**：单位写错要等数据进库、被拿去做加权/成交额计算时才暴露，期间数据「形状对、量级错」，混进快照后读面分辨不出。

<a id="DATA-MACRO-UNIT-ROW"></a>

### DATA-MACRO-UNIT-ROW · `TUSHARE_TOKEN` 有值时 data-service 拒起：宏观 `value` 单位随行 [P0] ✅ 2026-12-08

- **① 背景与依据**：真栈验收（`tellurion:docs/reviews/2026-12-08/v3-0-closure.md` §9.6）实测：`TUSHARE_TOKEN` 有值时 data-service 启动即退出——`DATA-SCHEMA-UNIT-GATE`（`759b7b3`）要求必填数值列声明单位，而 `tushare_macro.macro_series.value` 是必填 float 却未声明。既有用例全走 `Transports{}`（关闸态），只记 warning，所以 CI 一直是绿的；**启用态（token 有值）从未被覆盖**。
- **② 落点**：`internal/ingest/declaration.go`（`SchemaField` 增 `UnitFromRow`）、`internal/ingest/units.go`（新增 `validateUnitFromRow` + `dataTypeUnitColumn`；`ErrUnitUndetermined` 文案给出第三条修法）、`internal/ingest/tushare_macro_adapter.go`（`value` 声明 `UnitFromRow: true`、`unit` 由可选改必填）、新增 `internal/ingest/units_enabled_test.go`（启用态回归 + 四条声明自洽用例）。
- **③ 判据**：`TestRegisterConnectors_EnabledPathsPassUnitGate`（生产可装配形态注册不报错，且待补列只剩关闸的 mootdx）、`TestTushareMacro_ValueDeclaresUnitSourceRow`（`value` 无静态单位但 `UnitFromRow`，`unit` 必填）、`TestUnitGate_UnitFromRowAcceptsCarriedUnit`、`TestUnitGate_UnitFromRowRejectsMissingCarrier`、`TestUnitGate_UnitFromRowRejectsOptionalOrNonStringCarrier`、`TestUnitGate_UnitFromRowRejectsStaticUnitToo`。
- **④ 裁决/口径**：「单位随行」是一等声明，不是豁免：数值列必须显式写 `UnitFromRow`，同 schema 必须有一列必填 string 的 `unit` 承载每行单位；与 `Unit`/`SourceUnit`/`Scale` **互斥**（又说随行又说固定 = 自相矛盾，拒收）。宏观序列的单位确实随指标而变（CPI/PPI 是 `%`、PMI 是指数点、M2 是亿元、汇率是报价），**不许**为了过闸编一个静态单位，也不许留空（留空 = 第三态「源没声明」）。
- **⑤ 证据**：先红后绿——红是事故原样（`tushare_macro.macro_series.value is required but declares no unit`），绿后全仓 `go build ./...` / `go vet ./...` / `go test ./... -count=1` 全 0；真栈复现修复：`TUSHARE_TOKEN=startup-gate-dummy docker compose … up -d --no-deps --force-recreate data-service` ⇒ `Healthy`、`/healthz` 200（修复前同一条命令是 `data-service wiring failed: … undetermined`）。破坏验证在**独立 worktree** 做，两条实测转红后逐字节还原复绿：(a) 把 macro `value` 改回「必填无单位」⇒ 启用态回归 + 声明用例红；(b) 让 `if field.UnitFromRow` 直接 `continue`（跳过校验）⇒ 三条拒收用例红。
- **⑥ 边界与残留（如实）**：① `unit` 由可选改必填只收紧**声明面**——`.Required` 全仓只被注册门与声明用例读取（`grep -n '\.Required' internal/` 可复核），运行期写入/读面行为不变；上游若真的返回空单位，落库仍是空串，读面应按「未披露」处理，属既有口径。② **mootdx 启用前仍会撞同一道门**：`mootdx.ohlcv_minute.volume` / `ohlcv_daily.volume` 仍是「必填无声明」（关闸态只是 warning），补声明需要真实源的单位口径，属 `DATA-MOOTDX` ⏸ 的重开条件，本单不猜。③ core 侧文档 `tellurion:docs/STACK-TEST-PREREQ.md` §4.6 记的是「规避姿势」，本节落地后该规避可以不再使用（文档保留作为历史与分诊依据）。

<a id="DATA-CONTRACTS-PIN-V017"></a>

### DATA-CONTRACTS-PIN-V017 · 升 contracts pin 到 v0.17.0：`MarketCap` / `OutDate` 可缺失语义改通 [P0] ✅ 2026-12-01

- **① 背景与依据**：contracts `v0.17.0`（CONTRACTS-REQ-02）把「拿不到」与「零值」分开：`market.Stock.MarketCap` → `*float64`（AD-7）、`market.IndexConstituent.OutDate` → `*time.Time`（AD-11）；同批 `dataprotocol.UnifiedDataPoint.VisibleAt` 也改为 `*time.Time`（闸门未填写 ≠ 可见于零时刻）。
- **② 落点**：`go.mod` / `go.sum`（`v0.11.0 → v0.17.0`）；`internal/store/reference.go`（读面去掉 `COALESCE(market_cap, 0)`、`out_date` NULL → `nil`）、`internal/store/reference_write.go`（新增 `nullIfNilFloat`；`out_date` 走 `nullIfNilTime`；非 nil 调出日必须晚于 `in_date`，含非 nil 零时刻拒写）、`internal/sync/index_history.go`（差分落 `&day`；排序新增 `outDateLess`，nil 排最后）、`internal/ingest/gate.go`（闸门把「未填写」翻成已填写指针）、`internal/assembly/assembly.go`（契约 `*time.Time` → 写面值类型，nil → 零值让整批门 fail-closed）、`internal/normalize/reconcile.go`（新增 `sameVisibleAt`：nil vs 有值算不同值）；文档 `docs/api-schema.md` §1.1 补可缺失字段口径。
- **③ 判据**：真库往返 `TestReferenceWriter_PG_ReferenceNullabilityRoundTrip`（写入 nil ⇒ 读回 nil；写入 `&0` ⇒ 读回 `&0`；真实值原值；`out_date` NULL ⇒ nil、有值 ⇒ 该日，含时点读面）；参数形状 `TestReferenceWriter_UpsertStocksDistinguishesNilAndZeroMarketCap`；读面 `TestIndexConstituentHistoryReturnsAllIntervals`（开放区间 `OutDate == nil`）；差分 `TestDeriveIndexConstituentIntervals_*`（`outDateIs` / `outDateIsOpen` 帮手）；对账 `TestDualSource/一方未填写可见时刻也算不同值`。
- **④ 裁决/口径**：**不折零**——`nil` 与 `0` 是两个事实（0 市值会污染加权；零时刻会被读成「已于公元 1 年调出」）；写入侧 nil → SQL NULL、显式 0 原样写 0；读出侧 NULL → nil，不做 `COALESCE` 兜底；`out_date` 指针非 nil 但零时刻视为非法入参（拒写），不当「缺失」蒙过去。
- **⑤ 证据**：`DATABASE_URL=…:15433/v04_hypertable_test` 下 `go test ./... -count=1` 全绿（总覆盖 68.9%，门 54%）；破坏验证（临时副本，共享树未改坏）：`nullIfNilFloat` nil→0 与读面 nil→零时刻两条均红（真库腿 + 单测腿），逐字节还原后复绿。
- **⑥ 边界与残留（2026-12-01 已逐条判定）**：① `market.Stock` / `IndexConstituent` 的 JSON 形状随契约变为「可缺失」（`omitempty`），G3 读面的消费方须按「缺键 = 未知」处理；② `Weight` 值类型：~~裁决不必改~~ → **已被 ADR-0015 推翻**（2026-12-01）：写面不再把 `0` 静默折成 `NULL`，改为拒收非法权重（`ErrInvalidIndexWeight`：非正 + 非有限）；容忍只在 adapter（缺列/空格子/不可解析 ⇒ `nil`；`0`、负值、字符串 `"NaN"`/`"Infinity"` 解析出的非有限值一律原样下传，不洗成 `nil`）；差分只「不覆盖未披露」；`ck_index_constituents_weight`（`weight IS NULL OR (weight > 0 AND weight <> 'NaN'::float8 AND weight < 'Infinity'::float8)`）把「只可能是正有限值或 NULL」落成库级事实（建表定义 + 既有库受保护回填两处）；契约类型仍不动（三态由 `ingest.IndexWeightRow` / `ingest.ConstituentInterval` 的 `*float64` 承载，无跨仓改动）；判据 `TestIndexConstituentWeightInvalidIsRejected` + 真库 `TestReferenceWriter_PG_DatabaseRejectsInvalidWeight`；③ `Dividend.PayDate` = **本仓真的不消费**（不是「本该消费没人接」）：零读/写代码、写者归 core `SaveDividendBatch`、`DATA-DIVIDENDS` ⏸ + ADR-0008 决策三 + db-schema §9，`POST /sync/dividends` 只在 `legacyREV17` 待迁移表；④ `MarketRegime.Sentiment` / `BacktestResult.MaxDrawdownDate` = **非本仓概念/产物**（全仓零引用；regime 派生归 analytics/core）。

<a id="DATA-V2-W1-TIMESCALE-BOOT-WIRING"></a>

### DATA-V2-W1-TIMESCALE-BOOT-WIRING · V2.0 W1 补：TimescaleDB 启动门接进 `cmd/dataservice` [P0] ✅ 2026-12-01

- **① 背景与依据**：D-02（`f593080`）只做到**包级** fail-closed——服务在缺 `timescaledb` 的库上照样起得来，只是第一次用宽表时报错，与 ADR-047 D3「V1 硬门禁、缺失即 fail-closed」不符（包级 fail-closed 不算数）。主任 2026-12-01 补单。
- **② 落点**：`cmd/dataservice/main.go`（`parseTimescaleMode` / `applyTimescaleGate`；`build()` 在 `store.Open` 之后、`applySchema` **之前**调用，`main` 把错误打成 `log.Fatalf`）；`docs/runbook.md` §1.5 与 §1.1 指针（开关取值、v2 验证 profile、失败原文样例、现有 dev 栈影响）；新增用例 `cmd/dataservice/main_test.go`。
- **③ 判据**：`TestParseTimescaleMode`（未设置 = `required`；`off`/`disabled` 关；拼错拒绝启动）、`TestTimescaleGateFailsClosed`（扩展缺失/版本过低/查询失败三种必错且带修复命令；`off` 不误拦）、`TestTimescaleGateIsWiredIntoBuild`（源码顺序断言：门必须在 `applySchema` 之前，否则 0002 的 `CREATE EXTENSION` 会把缺失悄悄补齐）、`TestBuildGateAgainstBareDatabase`（真库腿：`TEMPLATE template0` 空库上 `required` ⇒ `build()` 报错且含 `CREATE EXTENSION` 修复命令；`off` ⇒ 正常装配）。
- **④ 裁决/口径**：**默认 `required`**（未设置即硬门禁，不搞"没配就放行"）；未知取值拒绝启动（与 `AUTH_INSECURE_EXPOSURE` 同口径）；`off` 只允许本地单库形态，且启动日志固定留一行 WARNING；门只在 `DATABASE_URL` 有值时生效（无 DSN 仍是既有的"明确没接线"503 形态，不属于宽表门）。
- **⑤ 证据**：`go test ./cmd/dataservice -run 'TestParseTimescaleMode|TestTimescaleGate|TestBuildGateAgainstBareDatabase' -v` 全绿（真库腿用 W1-02 钉版本容器的 `v04_noext_test`）；`go build ./... && go vet ./... && go test ./...` 全绿；开关与 profile 写进 `docs/runbook.md` §1.5。
- **⑥ 残留与重开条件（如实）**：① 自增主键表仍不能转 hypertable（`capital_flow` / `top_list` / `limit_up_pool` / `hot_search` / `market_activity`，以及 `news` / `announcements` / `adjust_baseline_changes` / `index_constituents` / `dividends` / `splits`）——实测报 `cannot create a unique index without the column …`，须先改主键/唯一约束形状（属 `internal/schema`）⇒ **重开条件 = 该主键形状改造单获批并落地**；② 压缩策略与连续聚合未做（vision V-04b 的剩余部分）；③ 存量表 `migrate_data => TRUE` 的生产演练未做（ADR-047 D5）；④ 现有 dev 栈（`tellurion-next` / `tellurion-realauth` 的 data-service 跑在无扩展的 `postgres:16-alpine` 上）在本门默认生效后必须显式 `DATA_TIMESCALE_VERIFY=off` —— 本仓不改别人的 compose，改动归各自部署面。

<a id="DATA-V2-W0-PIT"></a>

### DATA-V2-W0-PIT · V2.0 W0：双时点落 schema + 读面 PIT 闸门 [P0] ✅ 2026-12-01（`4701bdf`）

- **① 背景与依据**：`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 W0 的 `I-V23.P1` / `I-V30.P1` / `I-V30.P2`；ADR-049 D1（PIT 过滤在 data 读面，不在 core）。
- **② 落点**：`internal/schema/visible_at.go`（`DualTime{EventTime, KnowledgeTime}` + 唯一谓词 `KnowledgeTimeVisibleAsOf`）、`internal/store/availability.go`（`PITGate`）、`internal/store/bars.go`（`ReadBarsAsOf`）、`internal/normalize/pit.go`、`internal/serving/{ports,aggregator,errors,export}.go`；文档 `docs/db-schema.md` §6.7 与 `docs/dataflow.md` 已同步。
- **③ 判据**：`TestVisibleAt`（E-V23-3）、`TestPITSemantics`（E-V30-3，与 contracts `market.OHLCV.VisibleBy` 真值表逐点对账）、`TestPITGate`（E-V30-3，8 子用例）；`go build/vet/test ./... -count=1` 全 0，总覆盖 59.0%（仓门 54%）。
- **④ 裁决**：`KnowledgeTime` 就是既有 `visible_at` 列（不另建列，同表两锚点必漂）；缺可知时间 fail-closed；`ReadBarsAsOf` 在 Go 侧逐行过闸而非 SQL 下推（缺失行必须可计数，SQL 过滤会静默丢行）；15m 仍「先聚合后过滤」（半桶不得提前放行）；G3 兼容读面 `ReadBars` 保持不过滤并注明边界。
- **⑤ 证据**：`reports/v2/{E-V23-3,E-V30-3}/mutation.log`（谓词边界翻转 / 改用 event_time 判可见 / store 闸门改读 `Date` 四条，改坏即红、逐字节还原后复绿）。
- **⑥ 残留（如实）**：无真 PG 腿（无 `DATA_TEST_DSN`，PG 专有分支按既有约定 skip）；`E-V30-2`（`TestPITAudit` 审计面）属 W2 `I-V30.P3`，本波不含。

<a id="DATA-V2-W1-LAKE-PARQUET"></a>

### DATA-V2-W1-LAKE-PARQUET · V2.0 W1 D-01：研发湖 Parquet 往返 + mmap 零拷贝 [P0] ✅ 2026-12-01（`1700dd0`）

- **① 背景与依据**：`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 W1 的 `I-V04.P1`；ADR-051 D1/D3/D4（列式库钉 `parquet-go/parquet-go v0.33.0`；零拷贝只覆盖文件字节；mmap 阈值 `B/op < 堆读 50%`）。
- **② 落点**：`internal/lake/{manifest,writer,reader,reader_mmap}.go` + `mmap_windows.go` / `mmap_unix.go`（新建包）；`tools/deps.go`（ADR-051 D5 的 tidier 锚点）按该条授权删除；`go.mod` / `go.sum` **未动**（W1-03 已钉版）。
- **③ 判据**：`TestParquetRoundTrip`（写→读→写 hash 三次相等；manifest 行数 == Parquet 行数）、`TestSchemaMismatch`（schema 不符拒绝写且**不落文件**）、`TestMmapEquivalence`（5000 行真实数据 mmap 与堆读逐字段位级相等；注入映射失败回退堆读且 1 条降级记录）；正式基准 `BenchmarkMmapRead` B/op 27,244 vs `BenchmarkHeapRead` 5,577,481 ≈ **0.49% ≪ 50%**（真实 172,581 行、落湖 5,543,820 字节）；包覆盖 83.2%；`go build ./...` / `go vet ./...` 退出码 0。
- **④ 裁决/口径**：行 10 列对齐 `market.ohlcv_daily_qfq`，时间一律定点（ISO 日期 + UTC 纳秒）；内容 hash = `schema_version + dataset + 排序后行` 的 canonical JSON sha256（创建时间/文件名/压缩编码不进 hash）；分区 `<root>/<dataset>/<from>_<to>/<hash>.parquet`；数据文件与 manifest 都先写 `.tmp` 再改名，坏输入在 `MkdirAll` 前返回；Windows mmap 的 `uintptr→unsafe.Pointer` 用等价位模式双关绕开 `go vet` 的 unsafeptr 规则（注释写明原因，语义仍是零拷贝视图）；映射失败降级、解码失败不降级。
- **⑤ 证据**：`reports/v2/E-V04-1/{report.md,metrics.json,bench-mmap.txt,mutation.log}`（`bench-mmap.txt` §1 = 包内正式基准，§2 = W1-03 仓外探针旁证；`mutation.log` 下半部分 = 两轮改坏应红/逐字节还原复绿）；数据夹具 `internal/lake/testdata/ohlcv_qfq_20260924_20261113.csv.gz`（部署库 `market.ohlcv_daily_qfq` 真实导出：2026-09-24~2026-11-13、31 个交易日、172,581 行，gz sha256 `8843889d…32dc`）。
- **⑥ 残留（如实）**：unix mmap（`mmap_unix.go`）已实现并随包编译，本机无 unix 环境未实测，留给 CI ubuntu 的 `go vet` / `go test`（含 `-race`）覆盖；Windows `-race` 未执行（本机 cgo 未启用）；Parquet 服务面导出归 D-04、生命周期归 D-05、两态身份归 D-03。另：执行期全仓 `go test ./...` 曾因另一路会话未入库的 `internal/normalize/reconcile*.go` 现红，与本单无关且未纳入本提交。

<a id="DATA-LISTING-WINDOWS"></a>

### DATA-LISTING-WINDOWS · point-in-time 上市/退市窗口 [P3] ✅ 2026-11-30 事实订正收口（已实装并已有消费者）

> **订正（2026-11-30）**：原文写「今天没有任何服务提供」「仍 ⏸ 的原因是没有消费者」，**两处均与代码不符**，已按实测订正并收口（原文与逐条订正移入 [`docs/archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md#DATA-LISTING-WINDOWS)）。
> **实测**：`GET /api/v1/stocks/listing-windows` 已实装（`internal/httpapi/server.go:155`、`internal/httpapi/policy.go:50-52`、`internal/store/reference.go:56-65`、`internal/httpapi/listing_windows_pg_test.go`）；消费者是 **core**（`tellurion:cmd/analysis/main.go:86-112,151-155` 启动期与 walk-forward 注入，偏差标记读面 `tellurion:cmd/analysis/handlers_listing_status.go`），不是 agent（agent 腿已于 2026-11-11 主动删除，属设计变更，不是缺消费者）。
> **数据前提**：`market.stocks` 的 `delist_date` 已有真实覆盖（2026-11-12 起 343 行，`DATA-REFDATA-JOB-WRITE`）。
> **仍缺（不影响本条收口，归 `CORE-V2-P1C-DELISTED-UNIVERSE`）**：「一次真实 run 里退市票确实进池」的整链证据在 core 侧，本仓端点不承担。

<a id="DATA-TRANSPORT-MULTI"></a>

### DATA-TRANSPORT-MULTI · 第二数据源接入边界与配置化挂载 [P2] ✅ 2026-12-01（按新口径改写并收口）

> **口径变更（2026-12-01，主任裁决）**：本条原口径是「多门路由 / 优先级 / 去重口径 + 每门真取数验收」，长期停在 ⏸（缺需求锚点）。新口径把范围降到 **「无缝支持第二数据源」**，验收条件 = **以后接入一个新数据源不需要改核心代码，只要动态挂载**。原文（含 2026-11-30 复核）移入 [`docs/archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md#DATA-TRANSPORT-MULTI)。
> **实际做到的程度**（ADR-0013）：① `internal/ingest/module.go` 立起挂载面 `SourceModule`（`Name` + `Factory(MountContext)`）与 `RegisterModule` / `RegisteredModules`；② `Mount(transports, MountConfig)` 把「内置 12 + 外部模块」装成注册表，`DATA_SOURCES` 决定链优先级与紧选择（未列出的模块登记但关闸），`DATA_SOURCE_<NAME>_<KEY>` 给模块配置，未知模块 / 坏工厂 / 名字不符一律**启动期失败**；③ `internal/ingest/connectors.go` 收敛成唯一一份 `builtinSpecs()`（`Connectors` / `ConnectorNames` / `builtinModules` 全部派生）；④ `assembly.Mount` 作为生产装配出口，`cmd/dataservice` 改成「登记模块 → 解析配置 → 挂载」，部署面零改动（全空 = 历史默认）；⑤ 非主源验收夹具 `internal/sources/mockfeed`（默认关闸）+ `TestMount_NewSourceConnectsWithoutCoreChanges` / `TestMockfeed_PointsFlowThroughTheSharedPipeline` 钉住边界。
> **明确没做（也不算本条义务）**：不给 Juchao / Xueqiu / Yahoo 补真取数验收，不定义跨源去重口径——它们是**逐门**的事，源进来时按模块自己的声明与用例各自验收；本条只保证「接进来不需要动核心」。
> **边界（如实）**：Go 静态链接要求模块包被 import，所以最小改动是「新增包 + `internal/sources.Register()` 一行 + 配置挂载」；核心链 / 闸门 / ETL / 写面 / 装配逻辑不改。验收与代价见 ADR-0013「代价与已知限制」。

<a id="DATA-MARKET-ACTIVITY"></a>

### DATA-MARKET-ACTIVITY · `market_activity` 写者 + 作业类型（B 集活跃度）[P3] ✅ 2026-12-16

- **① 目标与依据**：给 B 集 `market.market_activity` 补写者和作业类型，让 core 已有的活跃度读口有数据。core 只读取证（`tellurion` 的 `pkg/domain/factor_def_seed.go`：`FactorMarketActivity` 公式 `turnover_rate / ts_mean(turnover_rate, 20) - 1`、`InputFields ["turnover_rate"]`、`Lookahead trade_date`；`pkg/strategy/expression/data_provider.go:49-53` 的 `activityFields` = `turnover_rate` / `turnover_rate_f` / `volume_ratio`，按 `cdom.MarketActivity` 与 bar 同日对齐）——消费字段与写面列（`symbol` / `trade_date` / 三列活跃度）逐一对应。只改 data 仓，core / contracts / 其他仓零改。
- **② 落点**：`internal/store/reference_write.go`（`MarketActivity` 行类型 + `UpsertMarketActivity`：`ON CONFLICT (symbol, trade_date, source)`，非 NULL 覆盖、NULL 不擦旧值，`as_of` 刷新）；`internal/sync/reference.go`（`JobTypeMarketActivity = "market_activity"` + `syncMarketActivity`：`start_date` / `end_date` 交易日区间必填、跨度 ≤ 400 天，逐日调 `FetchDailyBasic` 取全市场截面）；`internal/store/write.go`（`daily_basic` 移出 `writeExcludedTypes`，收编后点位管线报 `ErrUnmappedDataType`，不再指向本表）；`cmd/dataservice` 零改（复用既有 `ReferenceRunner` 装配，不新增第二套调度）。
- **③ 判据**：`internal/sync` 的 `TestReferenceRunner_MarketActivityPersistsAllFields`（三列 + `as_of` + `source` 缺省回落；nil 保持 nil；同参数重跑行不变）/ `TestReferenceRunner_MarketActivityEmptyRangeIsNotAnError`（整段节假日 ⇒ 0/0 成功）/ `TestReferenceRunner_MarketActivityRequiresBoundedPeriod`（缺区间 / 反向 / 超跨度 ⇒ `ErrInvalidParams` 且一次请求都不发）；`internal/store` 的 `TestReferenceWriter_UpsertMarketActivityShapes`（空数据不开事务、SQL 目标表与冲突键、显式 0 与 nil 的落值、四类非法行拒写）+ `TestWriter_DailyBasicIsNotAPointType`；真库腿 `TestReferenceWriter_PG_UpsertMarketActivityIsIdempotentAndKeepsNulls`（复合键去重、同参数逐字节不变、NULL 不擦旧值、`as_of` 刷新）。
- **④ 口径**：`market_activity` 是 **B 集**（`as_of` 锚点、无 `visible_at`），不走 `BulkInsert`；写面语义是参考数据的「后到者覆盖非 NULL 列」，不是点位流的「异内容整批回滚」。`source` 参与唯一键（DDL `UNIQUE (symbol, trade_date, source)`）。缺失 ≠ 0（nil → SQL NULL，显式 0 原样写 0）。作业类型 `market_activity` 与活跃度 data_type（`daily_basic`）不是同一字面值——`daily_basic` 参考腿仍写估值表 `market.daily_basic`。
- **⑤ 证据与未验证（如实）**：本地 `gofmt -l` 空；`go build ./...` / `go vet ./internal/...` / `go test ./internal/store ./internal/sync ./internal/httpapi -count=1` 全绿。**PG 真库腿已在 CI 跑通**：CI run `49608812316`（merge commit `f75ca5c`）与 `49609307474`（merge commit `c9e48b6`）均全绿，`internal/store` 两次均 `ok`（含 `-race` 腿，`TestReferenceWriter_PG_*` 真跑），整份日志 **0 条 `--- SKIP`**；job 级已注入 `DATA_TEST_DSN` / `DATABASE_URL`（`.github/workflows/ci.yml` 两变量同指 CI 临时库 `tellurion_data_test`，并起 `postgres:16` service）。**未验证（运维腿，不阻塞本单）**：未跑真 Tushare 栈——无 `TUSHARE_TOKEN`，未做作业级真取数与部署库首灌。
- **⑥ 边界与残留**：只补 `market_activity` 一条腿，不扩大到 `daily_basic` 其他字段或其他因子；不新增读端点（core 读口走自己的表）；不新增调度（作业类型登记进既有 `ReferenceRunner`）。
- **⑦ 提交与合并（如实）**：实现提交 `3f0389b`（分支 `feat/data-market-activity`，基于 `main@dbdbfb1`），文档补充 `5b75c12`；PR **#5** merge commit `f75ca5c`。
- **⑧ 旁注（不计本单）**：PR #5 head 的 `pull_request` run `49608797315` 是红的，红在 `TestEvidencePG*` 并发自建 `ingest` schema 撞 `pg_class_relname_nsp_index`（`SQLSTATE 23505`），与本条无关；要修另立单，不在本条处理。

#### 2026-11-30 v2.0 门禁：本仓不新立单（附理由）

> 来源：`tellurion-docs:docs/design/v2-0-target-architecture.md` §4/§6/§9。本仓有目标增量（只读研究快照导出、按 S3 加日频宽度），但都**没有可开工条件**，故只登记判断，不立空单。

- **只读研究快照导出（`DATA-V2-READONLY-SNAPSHOT-EXPORT`）**：`ADR-042` 已于 2026-11-30 生效（授权代裁）；**✅ 2026-11-30 收口**——`GET /datasets/{hash}/export`（业务路由 27→28、总数 29→30），导出即 PIT（未来行 500 `export_pit_violation`）、`export_id` 不可变/幂等（异字节 500 `export_conflict`）、未登记版本显式标注、未引用对象 7 天回收、无对象存储时流式零落盘。原文与施工记录见归档。
- **resolve 鉴权（`DATA-V2-RESOLVE-AUTH`，互指 `CORE-V2-P1A-RESOLVE-AUTH`）**：**✅ 2026-11-30 收口**——401 稳定码 `unauthenticated`；未登记版本改走 200 + 空 `metadata.data_version`（不再 409，删 `ErrEmptyDataVersion`）。原文与施工记录见归档。
- **`as_of` 不是身份（`DATA-V2-SNAPSHOT-ASOF-NOT-IDENTITY`，跨仓主单，互指 `CORE-V2-P1A-SNAPSHOT-ASOF-NOT-IDENTITY`）**：✅ 2026-11-30 收口——`sameMetadata` 不再比 `as_of`，同内容换 `as_of` 二次 resolve 不再 500、hash 不变；内容变仍是新 hash 而非 500。原文与施工记录见归档。
- **数据版本进快照身份的 C-2 议题（已裁：入 hash，ODR-075 D2）**：本仓**不需要新端点**，但需要一条**前置语义单** `DATA-V2-DATA-VERSION-SEMANTICS`——`data_version` 必须由数据内容 / 批次派生、可复算、稳定。该单交付前，core 侧填进 hash 的版本号不可信。**✅ 2026-11-30 收口**（原文与施工记录见归档）。
- **P1c 退市标的**：本仓端点与退市数据（343 行）已具备，证据责任在 core（`tellurion:CORE-V2-P1C-DELISTED-UNIVERSE`），本仓不重复立单。
- **不做**：计算因子、写生产缓存、存回测结果（目标 §4 明写「不计算因子、不写生产缓存」）。

<a id="DATA-V2-DATASET-IDENTITY-READ"></a>

### DATA-V2-DATASET-IDENTITY-READ · 按 `dataset_hash` 查已登记数据集身份（只读）[P2] ✅ 2026-12-01

> 档 5（v2 门禁）· 来源：`tellurion-docs:docs/adr/adr-043-provenance-readsurface-freeze-and-dataset-identity-openness.md`（ADR-043 D3：版本归 data、状态由消费者派生、core 读面不加字段）· 互指：`tellurion:docs/TASKS.md` → `CORE-V2-P1A-DATA-VERSION-READSTATUS`（同批改判为派生口径 + 冻结守卫）

- **① 目标**：给机器（报表 / agent）一条**按 `dataset_hash` 查身份**的只读通道，返回该数据集**当时登记**的 `data_version` 与 `data_version_registered`；不返回 bar 数据，不新建 Manifest 表。
- **② 重开依据（2026-12-01）**：analytics 的 `E-V06-2`（真实数据校准报告）需要「证明这段行情属于某一版快照、可否落库复用」；其唯一市场数据读面 `internal/upstream.BenchmarkReader` 是 benchmark 语义，拿不到可寻址的校准序列。设计侧 `V-06` 对 data **无新增要求**（落点全在 kit `statistics/process` 与 core `pkg/risk`、`pkg/backtest`），真正缺的正是本条挂起单：**按 hash 的身份可追**。重开条件「出现真实机器消费者」成立。
- **③ 落点**：`internal/serving/identity_registry.go`（新建：`RegisteredSnapshot` / `IdentityRegistry` / `MemoryIdentityRegistry` / `FileIdentityRegistry`，追加式 JSONL 轻量索引）；`internal/serving/{aggregator,errors}.go`（`resolve` 成功且身份成立时登记；新增 `ErrIdentityNotRegistered` 与 `RegisteredIdentity`）；`internal/httpapi/{server,policy}.go`（`GET /datasets/{hash}/identity`，业务路由 28→29、总数 30→31）；`cmd/dataservice/main.go`（`DATA_DATASET_IDENTITY_DIR` 选形态，未设 = 进程内 + 启动提示）；文档 `docs/api-schema.md` §1/§2、`docs/dataflow.md` §2/§3/§4、`docs/ARCHITECTURE.md` §5.1/§9、`docs/runbook.md` §1.1、`AGENTS.md`。
- **④ 口径（裁决）**：① **登记即事实**——同 hash 二次登记必须完全相同（`ResolvedAt` 除外，保留首次可见时刻），不同即 `ErrIdentityMismatch` 且**零写入**；② **不现算**——身份面绝不重新物化当前库（订正后旧 hash 不可复算），未登记 ⇒ 404 `dataset_identity_not_registered`；③ **登记面形态**——`DATA_DATASET_IDENTITY_DIR` 有值则落盘（跨重启可查），未设则进程内（重启后 404，fail-closed），索引不自洽即拒绝启动；④ **登记失败即 resolve 失败**（不许一边返回 hash 一边没登记上身份）；⑤ `data_version` 为空 = 身份不成立 ⇒ 不登记；非空但非登记形状仍登记，`data_version_registered=false` 明确标注「禁复用 / 禁声明重放一致」；⑥ **不改** `DatasetSnapshotInput` / hash 算法 / core 读面 15 键，不回填历史 run，不新建表。
- **⑤ 验收**：`go test ./internal/serving -run 'Identity' -v`（`TestMemoryIdentityRegistry` 幂等/拒绝覆盖/缺参、`TestFileIdentityRegistrySurvivesRestart` 重启可查+重复登记不追加行+冲突零写入、`TestFileIdentityRegistryRejectsCorruptedIndex` 坏行/自相矛盾拒起、`TestResolve_RegistersSnapshotIdentity`、`TestResolve_UnregisteredDataVersionHasNoIdentity`、`TestResolve_IdentityIsHistoricalFactAfterContentChange` 内容变⇒新 hash 且旧 hash 登记不变、`TestResolve_FailsClosedWhenRegistrationFails`）；`go test ./internal/httpapi -run 'TestDatasetIdentity' -v`（200 形状 / 404 稳定码 / 重启后逐字节一致）；`go test ./internal/httpapi -run TestRouteTableEqualsServedPolicy -v`（31 条逐条点名）。
- **⑥ 边界与残留**：① 本仓只做「登记 + 只读查询」，派生状态与复用决策归消费方；② 行情本体仍走 `/datasets/resolve` + `/datasets/{hash}`，**不新增逐 bar / 校准专用端点**；③ `Snapshot(hash)` 仍只读进程内缓存——重启后按 hash 取 bar 仍需重新 resolve（导出是持久复用的那条腿，见 `dataflow.md` §2「只读研究快照导出」）；④ 登记条目无保留期（只追加、量级 = resolve 过的快照数），回收策略等出现真实容量压力再立单。

#### 2026-11-13 五角审查 · 档 4 / 档 5（已收口）

> `DATA-CI-GATES` 与 `DATA-ROUTE-COUNT-CLARIFY` 均已 ✅（2026-11-13），原文与施工记录在归档「2026-11-13 收口」节，索引见归档顶部检索表。

<a id="DATA-M0-UNIVERSE-SPEC"></a>

### DATA-M0-UNIVERSE-SPEC · V3.0 M0 `UniverseSpec` owner 纵切（不可变版本账 + as_of 解析）[P0] ✅ 2026-12-06

- **① 背景与依据**：`tellurion-docs:docs/design/v3-0-m0-implementation-design.md`（`f435309`）§2.2 / §3 / §4.2 / §7.2 / §9.1；ADR-053（Accepted，非亲签）判 `UniverseSpec` owner = data。M0 只做协议化研究最小切片，不做动态股票池、不建第二证据账、不做 M1–M4。
- **② 落点**：`internal/schema/research.go`（`market.universe_specs` DDL：主键 `(universe_id, version)`、`content_hash` 唯一、`canonical TEXT`、三条库层 CHECK 钉死 `retrospective_replay` / `research_only` / `not_asserted`）；`internal/universe/{errors,spec,resolve}.go`（contracts/research 的**唯一适配层**：哨兵翻译 / canonical-hash 回环 / as_of 解析）；`internal/store/universe_specs.go`（只插不改的 PG 登记/读回 port）；`internal/httpapi/research_universe.go` + `server.go` 路由 + `policy.go` 档位（3 条内部研究面，业务 29→32 / 总数 31→34）；`cmd/dataservice/main.go`（接线）；`internal/universe/testdata/universe_50.json`（50 票夹具：20 退市 + 30 存续，逐票 reason/source/listed/delisted）；文档 `api-schema.md` §1/§1.3/§2、`db-schema.md` §1.9/§9.1、`dataflow.md` §2。
- **③ 判据**：`internal/universe` 的 `TestFixture50_RegistersRetrospectiveResearchOnly`（夹具口径 + 20/30 拆分 + 回环）/ `TestUniverseSpecHashMismatch`（破坏验证 1：改字节不换 hash ⇒ `hash_mismatch`）/ `TestUniverseSpecUnknownField`（点名字段）/ `TestUniverseSpecUnknownEnum`（`pit_certified` 拒）/ `TestUniverseSpecVersionRejected` / `TestDecodeIntegrity` / `TestUniverseResolutionRetrospectiveNotPIT`（恒 `pit_eligible=false`）/ `TestDelistedMembership`（退市日当天在市、次日剔除）/ `TestMissingListingDataUnavailable`（缺 listing ⇒ 50 票全 `unavailable`、`symbols` 空、`incomplete`）；HTTP `TestResearchUniverseRegisterAndRead`（201/200 幂等/404）/ `TestResearchUniverseHashMismatch` / `TestResearchUniverseUnknownField` / `TestResearchUniverseResolve`（退市边界）/ `TestResearchUniverseResolveMissingListing` / `TestResearchUniverseResolveBadAsOf` / `TestResearchUniverseFailClosedWhenUnwired`（503）；真库 `TestUniverseSpecStore_PG_RestartRead`（新连接池重启可读）/ `_PG_Immutable`（同身份异内容 409）/ `_PG_HashConflict`（同 hash 异身份 409）/ `_PG_ChecksRejectFakePIT`（绕过 Go 直接 INSERT 伪造声明被库拒）；`TestRouteTableEqualsServedPolicy` 34 条逐条点名。
- **④ 裁决/口径**：canonical 与 hash **只在 contracts/research 实现**，`content_hash` 不进 canonical、读回逐字节对拍（不符 ⇒ 500 `universe_integrity`）；登记即冻结、无 UPDATE，修订只能新版本；显式 symbols **不是**历史 Universe PIT 合格，bar 读取仍走 `ReadBarsAsOf`；缺 listing 数据给**不可判**（200 `incomplete` + 逐票 `unavailable`，不入选、不默认放行）；退市后不得伪造成交；`unavailable`（数据不可判，本端点 200）与 `environment_failed`（依赖故障口径）分属两层。
- **⑤ 证据**：`go build ./... && go vet ./... && go test ./...` 在 contracts **真实发布 tag `v0.25.0`** 下全绿（不再用本地 `go.work` / `replace`）；真库腿在 `tellurion_data_test` 上跑过 `TestUniverseSpecStore_PG_*` 全绿；破坏验证真做：改字节不换 hash 红、`pit_certified` 红、退市次日仍入选红、缺 listing 默认放行红，逐字节还原后复绿。依赖版本：contracts `v0.25.0`（`research/` 包随该 tag 发布）。
- **⑥ 边界与残留 / 不做的后果**：`ResearchSpec` / `LabelSpec` / `ResearchProtocol` 归 orchestration / analytics，本仓不复制、不建第二证据账；不做动态全市场股票池、不做标签生成 / 训练 / WFA 计数（那些是 M1+）。若不做：orchestration / agent 拿不到可寻址、可校验的票池身份，50 票重放只能靠「口头约定名单」，也就无法证明两次重放用的是同一份 Universe。

<a id="DATA-REPOGUARD-ROOT-IDENTITY"></a>

### DATA-REPOGUARD-ROOT-IDENTITY · repoguard 仓根判据改为 go.mod module 标识 [P3] ✅ 2026-12-16

- **① 原断言**：`internal/repoguard/guard_test.go` 的 `repoRoot(t)` 要求 `filepath.Abs` 后的仓根路径 `strings.HasSuffix(abs, "tellurion-data")`。它守的是 `TestNoCrossSchemaWritesInProductionSQL`（G2 ③② 静态边界护栏）：护栏靠 `runtime.Caller(0)` 往上两级定位仓根再全仓扫生产 Go 的 SQL 常量，**必须确认自己确实在 data 仓内跑**，否则扫描面落到别的仓或错误目录时「零命中」会被误读成「没有越界写」。
- **② 问题**：判据绑在**检出目录名**上。本地并行会话 / Agent 沙箱的检出目录是 `tellurion-data-<hash>` 这类，`HasSuffix("tellurion-data")` 恒假 ⇒ 该用例必红；CI 的检出目录名恰好是 `tellurion-data`，所以 CI 一直看不到。目录名是环境属性，不是仓身份。
- **③ 新判据**：读 `<root>/go.mod` 的 `module` 行，值必须逐字等于 `tellurion-data`（`internal/repoguard` 的 `checkRepoRoot(root)`）；读不到 `go.mod`、或 module 不是该值（别的仓、任意目录）一律 `t.Fatalf`。目录名不再参与判定，但「必须在本仓内运行」的强度不降：别的仓 module 名不同，错误目录没有这份 `go.mod`。
- **④ 判据自证**：新增 `TestRepoRootGuardUsesModuleIdentity`——本仓根通过；`module tellurion-core` 的临时目录被拒；无 `go.mod` 的临时目录被拒。
- **⑤ 验证**：带哈希后缀目录 `/workspace/tellurion-data-x90y23l5` 跑 `go test ./internal/repoguard -count=1` 绿；复制到常规名目录 `/tmp/tellurion-data` 跑同命令绿；两处 `go build ./...` / `go vet ./...` 绿。
- **⑥ 边界**：只改测试侧仓根判据与台账，零生产代码、零 DDL、零接口、零依赖变更。
