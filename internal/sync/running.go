package syncjob

// 进程内「在飞作业」的取消句柄表。
//
// 等价物是 core `pkg/sync` 的 `JobService.SetRunningCanceller` +
// `WorkerPool.running`（AUD-49）：把行改成 `cancelled` 只告诉了数据库，执行体
// 是另一个 goroutine，手里握着**自己的** ctx 与**自己**的那份作业副本 ——
// 不取消那个 ctx，它会继续对着上游拉几个小时，而接口已经回了 200。
//
// 为什么本仓还需要它（不是已经有租约了吗）：租约确实能让执行体在下一次心跳
// （`DefaultHeartbeatInterval` = 20s）发现行已不归自己并自行中止，但那是**兜底**
// 而不是「立刻停」；取消是用户按下的按钮，延迟要按「一次心跳」而不是「无限」。
// 两条腿分工：
//   - 本地命中（本进程在跑）⇒ 立刻 cancel，返回 true；
//   - 本地未命中（跨进程 / 上一进程遗留的 running 行）⇒ 返回 false，
//     由持有方的下一次心跳拿到 `ErrLeaseLost` 后中止（见 worker.go 的 heartbeat）。
//
// 句柄按 **job ID** 登记，用句柄指针身份做注销校验：同一个 ID 被重试后重新领取
// 时，上一轮遗留的注销不得把新一轮的句柄摘掉。

import (
	"context"
	"sync"
)

// RunningRegistry 是本进程内在飞作业的取消句柄表。
type RunningRegistry struct {
	mu     sync.Mutex
	handle map[string]*runningHandle
}

// runningHandle 是一次执行的句柄。用指针是为了让「还是我登记的那一个」
// 可以用身份判断 —— context.CancelFunc 本身不可比较，只能与 nil 比。
type runningHandle struct {
	cancel context.CancelFunc
}

// NewRunningRegistry 构造注册表。由装配层显式创建并同时交给 Worker（登记）
// 与队列的 canceller（取消），零值不可用。
func NewRunningRegistry() *RunningRegistry {
	return &RunningRegistry{handle: make(map[string]*runningHandle)}
}

// register 登记一个在飞作业的取消句柄，返回句柄本身供 unregister 做身份校验。
// nil 注册表（未接线）是合法的：登记变成空操作，取消只剩租约兜底，不 panic。
func (r *RunningRegistry) register(id string, cancel context.CancelFunc) *runningHandle {
	if r == nil || cancel == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.handle == nil {
		r.handle = make(map[string]*runningHandle)
	}
	h := &runningHandle{cancel: cancel}
	r.handle[id] = h
	return h
}

// unregister 摘掉句柄，但**只有它还是自己登记的那一个**才摘。
func (r *RunningRegistry) unregister(id string, h *runningHandle) {
	if r == nil || h == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if current, ok := r.handle[id]; ok && current == h {
		delete(r.handle, id)
	}
}

// Cancel 打断本进程内在飞的 jobID，返回是否真的找到了在飞的执行体。
//
// 返回 false 表示「这里没有它的在飞执行体」—— 对 `pending` 作业与
// 「上一进程遗留的 running 行」都是正常答案，不是错误：行已经由调用方结算成
// `cancelled`，而租约模型保证另一个进程里的持有者会自行中止。
func (r *RunningRegistry) Cancel(id string) bool {
	if r == nil {
		return false
	}
	r.mu.Lock()
	h, ok := r.handle[id]
	r.mu.Unlock()
	if !ok || h == nil || h.cancel == nil {
		return false
	}
	h.cancel()
	return true
}

// Count 返回本进程在飞的作业数（自省 / 测试用）。
func (r *RunningRegistry) Count() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.handle)
}
