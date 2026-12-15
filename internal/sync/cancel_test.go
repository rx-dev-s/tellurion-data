package syncjob

// 取消在飞作业的护栏（core AUD-49 的等价语义）。
//
// 缺陷的两层与 core 一模一样，缺任何一层测试都是假的：
//  ① **执行体收不到信号**：只把行改成 `cancelled` 告诉不了那个 goroutine，
//     它会继续对着上游拉几个小时；
//  ② **终态被写回**：worker 手里那份 `Job` 是内存副本，收尾时若照样写
//     `failed`/`succeeded`，就会把用户主动的取消改写成故障或成功。
//
// 所以下面既有「执行体是否真的停了」的断言，也有「行是否仍是 cancelled、
// 有没有被写终态」的断言。只断言 ① 会漏掉 ②，只断言 ② 会漏掉 ①。

import (
	"context"
	"errors"
	"testing"
	"time"
)

// ── 注册表本身 ──

func TestRunningRegistry_CancelOnlyHitsRegisteredHandle(t *testing.T) {
	var reg *RunningRegistry
	if reg.Cancel("anything") {
		t.Fatal("nil 注册表必须返回 false（未接线时取消只剩租约兜底）")
	}
	if reg.Count() != 0 {
		t.Fatalf("nil 注册表 Count = %d, want 0", reg.Count())
	}

	reg = NewRunningRegistry()
	if reg.Cancel("nobody") {
		t.Fatal("没登记的作业必须返回 false —— 调用方靠它区分「真打断了」和「只是改了行」")
	}

	ctx, cancel := context.WithCancel(context.Background())
	reg.register("job-1", cancel)
	if reg.Count() != 1 {
		t.Fatalf("Count = %d, want 1", reg.Count())
	}
	if !reg.Cancel("job-1") {
		t.Fatal("登记过的在飞作业必须能取消")
	}
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("取消没有传到执行体的 ctx —— 这正是 AUD-49 的第一层")
	}
}

// 重试后同一个 ID 会被重新领取并换一个新句柄；上一轮的注销不得把新一轮的摘掉。
func TestRunningRegistry_StaleUnregisterKeepsTheNewHandle(t *testing.T) {
	reg := NewRunningRegistry()

	first, firstCancel := context.WithCancel(context.Background())
	defer firstCancel()
	h1 := reg.register("job-1", firstCancel)

	second, secondCancel := context.WithCancel(context.Background())
	defer secondCancel()
	reg.register("job-1", secondCancel)

	reg.unregister("job-1", h1)
	if reg.Count() != 1 {
		t.Fatalf("旧句柄的注销摘掉了新一轮的句柄：Count = %d, want 1", reg.Count())
	}
	if !reg.Cancel("job-1") {
		t.Fatal("新一轮的句柄应该还在册")
	}
	select {
	case <-second.Done():
	case <-time.After(time.Second):
		t.Fatal("取消没有打到新一轮的 ctx")
	}
	select {
	case <-first.Done():
		t.Fatal("取消不该打到上一轮已经结束的 ctx")
	default:
	}
}

// ── worker 侧：取消不写终态 ──

// TestWorker_CancelStopsExecutionAndWritesNoTerminalState 是取消语义的主回归。
func TestWorker_CancelStopsExecutionAndWritesNoTerminalState(t *testing.T) {
	store := newFakeJobStore()
	exec := &blockingExecutor{ran: make(chan struct{})}
	worker := &Worker{Store: store, Runner: NewRunner(exec), ID: "w1", Running: NewRunningRegistry()}

	done := make(chan struct{})
	go func() {
		defer close(done)
		worker.runOne(context.Background(), Job{ID: "job-cancel", JobType: "ohlcv_daily_qfq"})
	}()
	<-exec.ran

	if worker.Running.Count() != 1 {
		t.Fatalf("执行中的作业必须在册，否则取消无从下手：Count = %d", worker.Running.Count())
	}
	if !worker.Cancel("job-cancel") {
		t.Fatal("在飞作业应该能被取消")
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker 没有因为取消而退出执行")
	}

	if got, ok := store.finish["job-cancel"]; ok {
		t.Fatalf("被取消的作业写了终态 %+v —— 行已被取消端点结算成 cancelled，这就是 AUD-49 的第二层", got)
	}
	if len(store.released) != 0 {
		t.Fatalf("被取消的作业不该走停机交还：%+v", store.released)
	}
	if worker.Running.Count() != 0 {
		t.Fatalf("作业结束后句柄必须注销，否则注册表泄漏：Count = %d", worker.Running.Count())
	}
	if worker.Cancel("job-cancel") {
		t.Fatal("作业结束后再取消必须返回 false")
	}
}

// 未接线（Running 为 nil）不得 panic：取消只剩租约兜底是合法状态。
func TestWorker_CancelWithoutRegistryIsFalse(t *testing.T) {
	worker := &Worker{Store: newFakeJobStore(), Runner: NewRunner(&fakeExecutor{}), ID: "w1"}
	if worker.Cancel("job-1") {
		t.Fatal("没有注册表时取消必须返回 false")
	}
}

// ── PG 腿：行侧结算 + canceller 接线 ──

// TestPGStoreCancelJobSettlesRowAndSignalsOnlyWhenRunning 钉住取消的两种状态：
// pending 只改行（没有在飞执行体），running 改行并打断；已终态一律拒且不改动。
func TestPGStoreCancelJobSettlesRowAndSignalsOnlyWhenRunning(t *testing.T) {
	ctx, pool := openLeaseTestPG(t)
	store := NewPGStore(pool, nil)

	var signalled []string
	store.SetRunningCanceller(func(id string) bool {
		signalled = append(signalled, id)
		return true
	})

	// ① pending：只改行，不打扰任何执行体。
	pendingJob, err := NewJob("ohlcv_daily", map[string]any{"symbols": []any{"600519.SH"}}, 1)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := store.CreateJob(ctx, pendingJob); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if err := store.CancelJob(ctx, pendingJob.ID); err != nil {
		t.Fatalf("CancelJob(pending): %v", err)
	}
	if len(signalled) != 0 {
		t.Fatalf("pending 作业没有在飞执行体，不该调 canceller：%v", signalled)
	}
	got, err := store.GetJob(ctx, pendingJob.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if got.Status != StatusCancelled || got.CompletedAt == nil {
		t.Fatalf("pending 取消后 = %+v", got)
	}

	// ② running：改行 + 打断，且原 worker 再也写不进终态。
	runningJob, err := NewJob("ohlcv_daily", map[string]any{"symbols": []any{"600519.SH"}}, 1)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := store.CreateJob(ctx, runningJob); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if _, err := store.ClaimJob(ctx, "w1"); err != nil {
		t.Fatalf("ClaimJob: %v", err)
	}
	if err := store.CancelJob(ctx, runningJob.ID); err != nil {
		t.Fatalf("CancelJob(running): %v", err)
	}
	if len(signalled) != 1 || signalled[0] != runningJob.ID {
		t.Fatalf("running 作业必须去打断在飞执行体：signalled = %v", signalled)
	}
	got, err = store.GetJob(ctx, runningJob.ID)
	if err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if got.Status != StatusCancelled || got.WorkerID != "" || got.CompletedAt == nil {
		t.Fatalf("running 取消后 = %+v（worker_id 必须清空，否则原 worker 还能写回终态）", got)
	}

	var lease time.Time
	if err := pool.QueryRow(ctx,
		`SELECT COALESCE(lease_until, 'epoch'::timestamptz) FROM ingest.sync_jobs WHERE id = $1`,
		runningJob.ID).Scan(&lease); err != nil {
		t.Fatalf("read lease: %v", err)
	}
	if !lease.Equal(time.Unix(0, 0).UTC()) {
		t.Fatalf("lease_until = %v, want NULL（行已取消，不该还挂着租约）", lease)
	}

	// 原 worker 的三条写路径都必须落空 —— 这就是「终态不会被复活」的证据。
	if err := store.FinishJob(ctx, runningJob.ID, "w1", StatusSucceeded, nil, ""); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("取消后 FinishJob = %v, want ErrLeaseLost", err)
	}
	if err := store.HeartbeatJob(ctx, runningJob.ID, "w1"); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("取消后 HeartbeatJob = %v, want ErrLeaseLost", err)
	}
	if got, err = store.GetJob(ctx, runningJob.ID); err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if got.Status != StatusCancelled {
		t.Fatalf("原 worker 把取消改回了 %s", got.Status)
	}

	// ③ 重复取消 / 已终态：ErrJobNotCancellable，且不改动既有状态。
	for _, id := range []string{pendingJob.ID, runningJob.ID} {
		if err := store.CancelJob(ctx, id); !errors.Is(err, ErrJobNotCancellable) {
			t.Fatalf("第二次取消 %s = %v, want ErrJobNotCancellable", id, err)
		}
	}
	finished, err := NewJob("ohlcv_daily", map[string]any{"symbols": []any{"600519.SH"}}, 1)
	if err != nil {
		t.Fatalf("NewJob: %v", err)
	}
	if err := store.CreateJob(ctx, finished); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if _, err := store.ClaimJob(ctx, "w1"); err != nil {
		t.Fatalf("ClaimJob: %v", err)
	}
	if err := store.FinishJob(ctx, finished.ID, "w1", StatusSucceeded, nil, ""); err != nil {
		t.Fatalf("FinishJob: %v", err)
	}
	if err := store.CancelJob(ctx, finished.ID); !errors.Is(err, ErrJobNotCancellable) {
		t.Fatalf("取消已成功作业 = %v, want ErrJobNotCancellable", err)
	}
	if got, err = store.GetJob(ctx, finished.ID); err != nil {
		t.Fatalf("GetJob: %v", err)
	}
	if got.Status != StatusSucceeded {
		t.Fatalf("取消把已成功的作业改成了 %s", got.Status)
	}

	if err := store.CancelJob(ctx, "does-not-exist"); !errors.Is(err, ErrJobNotFound) {
		t.Fatalf("取消不存在的作业 = %v, want ErrJobNotFound", err)
	}
}
