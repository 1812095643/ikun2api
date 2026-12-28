package adminassistant

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/httputil"
)

type worker struct {
	busy    sync.Mutex // 群聊、坐席、汇报及审批后的单图识别共用同一槽。
	r       *Runtime
	name    string
	dial    func(context.Context) (net.Conn, error)
	gateway http.Handler
	mu      sync.Mutex
	current lease
	cancel  context.CancelCauseFunc
}

func newWorker(r *Runtime, gateway http.Handler, name string) (*worker, error) {
	if gateway == nil || !isAgent(name) && name != "shared" {
		return nil, ErrWorker
	}
	w := &worker{r: r, name: name, gateway: gateway}
	if r.builtin {
		w.dial = dialBuiltin
		return w, nil
	}
	path, err := socketPath(r.store.dir, name)
	if err != nil {
		return nil, err
	}
	w.dial = func(ctx context.Context) (net.Conn, error) { return dialWorker(ctx, path) }
	return w, nil
}

func (w *worker) interrupt(task, agent string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil && (task == "" || task == w.current.task) && (agent == "" || agent == "all" || agent == w.current.agent) {
		w.cancel(ErrLease)
	}
}

func (w *worker) work() {
	var reportCheck time.Time
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-w.r.ctx.Done():
			return
		case <-tick.C:
		}
		if w.r.disabled.Load() {
			continue
		}
		w.r.workGate.RLock()
		slots := w.r.currentLimits().Slots
		if slots == 2 || w.name != Zhengxiatou {
			agent := w.name
			if slots == 1 {
				agent = ""
			}
			if w.busy.TryLock() {
				w.poll(agent, slots, &reportCheck)
				w.busy.Unlock()
			}
		}
		w.r.workGate.RUnlock()
	}
}

func (w *worker) poll(agent string, slots int, reportCheck *time.Time) {
	l, err := w.r.store.claim(w.r.ctx, agent, slots)
	if errors.Is(err, ErrNotFound) && w.r.reports != nil && time.Now().After(*reportCheck) {
		*reportCheck = time.Now().Add(3 * time.Second)
		if w.workReport(agent) {
			return
		}
	}
	if errors.Is(err, ErrNotFound) && w.r.deliver != nil {
		// 先领取群聊任务，再用同一个执行槽处理工单。
		w.workTicket(agent)
	} else if err == nil && !l.terminal {
		w.execute(l)
	}
}

func (w *worker) execute(l lease) {
	// 一个任务最多使用一个心跳协程；租约、发起人的会话或协调器任一失效便中断推理。
	parent := w.r.ctx
	stop := func() {}
	if l.deadline > 0 {
		parent, stop = context.WithDeadlineCause(w.r.ctx, time.UnixMilli(l.deadline), ErrTimeout)
	}
	defer stop()
	authorized, expire := context.WithDeadlineCause(parent, l.session.ExpiresAt, ErrSession)
	defer expire()
	ctx, cancel := context.WithCancelCause(authorized)
	w.mu.Lock()
	w.current, w.cancel = l, cancel
	w.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := w.r.check(ctx, l); err != nil {
					cancel(err)
					return
				}
				if err := w.r.store.renew(ctx, l); err != nil {
					cancel(err)
					return
				}
			}
		}
	}()
	defer func() {
		cancel(nil)
		<-done
		w.mu.Lock()
		w.current, w.cancel = lease{}, nil
		w.mu.Unlock()
	}()
	err := w.run(ctx, l)
	if err == nil && l.cfg.Permission == "full" && l.session.binding == "" && w.r.CanRun() {
		// 预览已释放运行租约，先停心跳，再用本执行槽消费本站预授权。不会额外启动 Worker。
		cancel(nil)
		<-done
		w.completeAutomatic(authorized, l)
	}
	if err == nil || w.r.ctx.Err() != nil {
		return
	}
	if cause := context.Cause(ctx); cause != nil {
		err = cause
	}
	state := "failed"
	if errors.Is(err, ErrSession) || errors.Is(err, ErrConflict) {
		state = "paused_auth"
	}
	if errors.Is(err, ErrLease) {
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		err = ErrTimeout
	}
	finishCtx, release := context.WithTimeout(w.r.ctx, 2*time.Second)
	defer release()
	_ = w.r.store.finish(finishCtx, l, state, publicError(err).Error(), "")
}

func publicError(err error) error {
	for _, safe := range []error{ErrUnavailable, ErrInput, ErrNotFound, ErrConflict, ErrQueue, ErrPaused, ErrCapacity, ErrBudget, ErrLease, ErrSession, ErrModel, ErrNoKnowledge, ErrSteps, ErrContext, ErrWorker, ErrTimeout, ErrTool, ErrBusy, ErrLarge, errTicketVisualMissing, errVisionUnsupported, errSupportImageChanged, errSupportImageUnclear, errSupportRepeated} {
		if errors.Is(err, safe) {
			return safe
		}
	}
	return ErrUnavailable
}

func (w *worker) run(ctx context.Context, l lease) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrWorker
		}
	}()
	r := w.r
	if err = r.check(ctx, l); err != nil {
		return err
	}
	if l.generation > 1 && l.session.binding == "" {
		if pending, e := r.continueCredit(ctx, l); pending || e != nil {
			return e
		}
	}
	grant, err := r.newGrant(ctx, l)
	if err != nil {
		return err
	}
	revoke := func() error {
		if grant == "" {
			return nil
		}
		cleanup, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		if err := r.ledger.RevokeIssuedGrant(cleanup, l.task, l.agent, grant, time.Now()); err != nil {
			return err
		}
		grant = ""
		return nil
	}
	defer func() { _ = revoke() }()
	req := roundRequest{Prompt: profile(l), Tools: roundTools(l), Model: l.cfg.Model, Context: l.cfg.ContextTokens, Output: l.cfg.OutputTokens}
	raw, _ := json.Marshal(req)
	budget := req.Context - req.Output - len(raw) - 800
	history, err := r.store.transcript(ctx, l, budget)
	if err != nil {
		return err
	}
	extra, err := r.restoreTools(ctx, l, &req, budget)
	if err != nil {
		return err
	}
	for {
		if err = r.check(ctx, l); err != nil {
			return err
		}
		defs, _ := json.Marshal(req.Tools)
		req.Messages, err = scaleHistory(history, extra, min(budget, req.Context-req.Output-len(defs)-len(req.Prompt)-1100))
		if err != nil {
			return err
		}
		conn, e := w.dial(ctx)
		if e != nil {
			return ErrWorker
		}
		result, e := exchange(ctx, conn, w.gateway, req, func(callCtx context.Context) (string, error) {
			if err := r.check(callCtx, l); err != nil {
				return "", err
			}
			k, err := r.key(callCtx, l.session.UserID, l.cfg)
			if err != nil {
				return "", err
			}
			if err = r.store.beginRound(callCtx, l); err != nil {
				return "", err
			}
			return k.Key, nil
		}, func(callCtx context.Context, text string) error {
			if !l.session.ExpiresAt.After(time.Now()) {
				return ErrSession
			}
			return r.store.delta(callCtx, l, text)
		})
		if e != nil {
			return e
		}
		if err = r.check(ctx, l); err != nil {
			return err
		}
		if result.Kind == "done" {
			// 完成状态一经发布即可被读取，先确认当前代次的工具凭证已撤销。
			if err := revoke(); err != nil {
				return ErrUnavailable
			}
			return r.store.finish(ctx, l, "completed", "", result.Text)
		}
		// 工具授权不延长到登录会话的寿命；每轮响应后在执行具体工具前轮换。
		// 这样模型思考时间不受 15 分钟凭证上限影响，旧凭证则立即撤销。
		// 轮换失败时旧授权仍可能有效，保留原凭证供退出清理。
		nextGrant, err := r.issueGrant(ctx, l, roundGrantScope(req.Tools), time.Now())
		if err != nil {
			return err
		}
		grant = nextGrant
		value, terminal, e := r.tool(ctx, l, grant, req.Tools, result.Call)
		if e != nil || terminal {
			return e
		}
		if result.Call.Name == "tool_search" {
			nextGrant, err = r.rotateTools(ctx, l, result.Call.Arguments["query"].(string), &req)
			if err != nil {
				return err
			}
			grant = nextGrant
		}
		extra = append(extra, transcriptLine{Role: "assistant", Call: result.Call}, transcriptLine{Role: "tool", Call: result.Call, Text: value})
	}
}

func workerBudget(ctx context.Context) (context.Context, func()) {
	return httputil.WithRequestBodyMemoryBudget(ctx, assistantMemoryBudget)
}

var assistantMemoryBudget = httputil.NewBodyMemoryBudget(320 << 20)
