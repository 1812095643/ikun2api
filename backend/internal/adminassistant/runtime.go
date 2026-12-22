package adminassistant

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	"github.com/MACOS-DO/sub4api/internal/service"
)

const coordinatorLock int64 = 7337899990784897011

type modelKeyReader interface {
	GetByID(context.Context, int64) (*service.APIKey, error)
}

type Runtime struct {
	reports       *notify.Center
	imConnections sync.Map
	imGate        sync.RWMutex
	monitoring    func() bool
	deliver       TicketSender
	business      http.Handler
	registered    map[string]bool
	decisions     sync.Mutex
	reviewMu      sync.Mutex
	reviewCancels map[string]context.CancelFunc
	disabled      atomic.Bool
	totp          *service.TotpService
	users         *service.UserService
	store         *store
	auth          agenttools.AdminSessionValidator
	db            *sql.DB
	leader        *sql.Conn
	models        modelKeyReader
	pricing       *service.PricingService
	dashboard     *service.DashboardService
	payment       *service.PaymentService
	ledger        *agenttools.ExecutionLedger

	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	start     sync.Once
	close     sync.Once
	online    atomic.Bool
	slots     int
	retention time.Duration
	workers   []*worker
	requests  chan struct{}
	streams   chan struct{}
}

func Open(db *sql.DB, auth *service.AuthService, models *service.APIKeyService, pricing *service.PricingService, dash *service.DashboardService, payment *service.PaymentService, totp *service.TotpService, users *service.UserService) *Runtime {
	if os.Getenv("AI_ASSISTANT_ENABLED") != "true" {
		return nil
	}
	dir := filepath.Clean(os.Getenv("AI_ASSISTANT_DATA_DIR"))
	slots, days := 2, 90
	var err error
	if v := os.Getenv("AI_ASSISTANT_ACTIVE_SLOTS"); v != "" {
		slots, err = strconv.Atoi(v)
		if err != nil {
			slots = 0
		}
	}
	if v := os.Getenv("AI_ASSISTANT_RETENTION_DAYS"); v != "" {
		days, err = strconv.Atoi(v)
		if err != nil {
			days = 0
		}
	}
	ledger, ledgerErr := agenttools.NewExecutionLedger(db)
	if ledgerErr != nil || auth == nil || models == nil || pricing == nil || dash == nil || payment == nil || slots < 1 || slots > 2 || days < 1 || days > 90 ||
		!filepath.IsAbs(dir) || !verifyMount(dir) {
		slog.Warn("AI 助理保持关闭：未配置独立且受限的本地存储或运行参数不正确")
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := db.Conn(ctx)
	if err != nil {
		slog.Warn("AI 助理保持关闭：不能建立协调器锁连接")
		return nil
	}
	var locked bool
	err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", coordinatorLock).Scan(&locked)
	if err != nil || !locked {
		discardLeader(conn)
		slog.Warn("AI 助理保持关闭：未取得该站点唯一协调权")
		return nil
	}
	s, err := openStore(ctx, filepath.Join(dir, "data"))
	if err != nil {
		discardLeader(conn)
		slog.Warn("AI 助理保持关闭：不能打开专用存储")
		return nil
	}
	if err = bindStore(ctx, conn, s.id); err != nil {
		_ = s.db.Close()
		discardLeader(conn)
		slog.Warn("AI 助理保持关闭：站点与本地存储不匹配")
		return nil
	}
	s.publicDB = db
	lifetime, stop := context.WithCancel(context.Background())
	r := &Runtime{totp: totp, users: users, store: s, auth: auth, db: db, leader: conn, models: models, pricing: pricing, dashboard: dash, payment: payment, ledger: ledger, ctx: lifetime, cancel: stop,
		slots: slots, retention: time.Duration(days) * 24 * time.Hour, requests: make(chan struct{}, 16), streams: make(chan struct{}, 8), reviewCancels: map[string]context.CancelFunc{}}
	var enabled bool
	if s.db.QueryRowContext(ctx, "SELECT enabled FROM assistant_switch WHERE singleton=1").Scan(&enabled) != nil || !enabled {
		r.disabled.Store(true)
	}
	return r
}

func bindStore(ctx context.Context, conn *sql.Conn, id string) error {
	_, err := conn.ExecContext(ctx, `INSERT INTO admin_ai_assistant_coordinator(singleton,store_id) VALUES(TRUE,$1)
		ON CONFLICT(singleton) DO NOTHING`, id)
	if err != nil {
		return err
	}
	var bound string
	if err = conn.QueryRowContext(ctx, "SELECT store_id::text FROM admin_ai_assistant_coordinator WHERE singleton").Scan(&bound); err != nil {
		return err
	}
	if bound != id {
		return ErrUnavailable
	}
	return nil
}

func discardLeader(conn *sql.Conn) {
	// 关闭底层会话，不能把仍持有 advisory lock 的连接还给连接池。
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
	_ = conn.Close()
}

func (r *Runtime) Start(gateway http.Handler) {
	if r == nil {
		return
	}
	r.start.Do(func() {
		names := agents[:]
		if r.slots == 1 {
			names = []string{"shared"}
		}
		for _, name := range names {
			w, err := newWorker(r, gateway, name)
			if err != nil {
				r.workers = nil
				r.Close()
				slog.Warn("AI 助理保持关闭：不能建立私有 Worker 通道")
				return
			}
			r.workers = append(r.workers, w)
		}
		r.online.Store(true)
		r.wg.Go(r.maintain)
		if r.reports != nil {
			r.wg.Go(r.sendReports)
			r.wg.Go(r.connectIM)
			r.wg.Go(r.processIM)
			r.wg.Go(r.deliverIM)
		}
		for _, w := range r.workers {
			r.wg.Go(w.work)
		}
	})
}

func (r *Runtime) Close() {
	if r == nil {
		return
	}
	r.close.Do(func() {
		r.online.Store(false)
		r.cancel()
		// 站内网关可能正在清理已取消的上游连接，不能无限拖延主服务退出。
		done := make(chan struct{})
		go func() { r.wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			slog.Warn("AI 助理停止等待超时，正在回收协调权")
		}
		_ = r.store.db.Close()
		discardLeader(r.leader)
	})
}

func (r *Runtime) Enabled() bool { return r != nil && r.online.Load() && r.ctx.Err() == nil }

func (r *Runtime) CanRun() bool { return r.Enabled() && !r.disabled.Load() }

func (r *Runtime) maintain() {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	nextCleanup := time.Now()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-ticker.C:
		}
		ctx, cancel := context.WithTimeout(r.ctx, 2*time.Second)
		if err := r.leader.PingContext(ctx); err != nil {
			cancel()
			r.online.Store(false)
			r.cancel()
			slog.Warn("AI 助理已暂停：协调器失去数据库连接，未继续执行")
			return
		}
		if r.decisions.TryLock() {
			_ = r.store.expireReviews(ctx)
			r.decisions.Unlock()
		}
		if err := r.store.recover(ctx, r.db); err != nil && !errors.Is(err, context.Canceled) && time.Now().After(nextCleanup) {
			slog.Warn("AI 助理暂未完成旧租约恢复")
		}
		if time.Now().After(nextCleanup) {
			_ = r.store.cleanup(ctx, r.retention)
			_, _ = r.db.ExecContext(ctx, `DELETE FROM admin_ai_task_authorizations WHERE id IN
			(SELECT id FROM admin_ai_task_authorizations WHERE expires_at < NOW() LIMIT 512)`)
			nextCleanup = time.Now().Add(10 * time.Minute)
		}
		cancel()
	}
}

func (r *Runtime) check(ctx context.Context, l lease) error {
	if !r.Enabled() || r.disabled.Load() {
		return ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := l.session.check(ctx, r.auth); err != nil {
		return err
	}
	if err := r.checkIM(ctx, l.session); err != nil {
		return err
	}
	return r.store.live(ctx, l)
}

func (r *Runtime) key(ctx context.Context, owner int64, cfg ModelConfig) (*service.APIKey, error) {
	if !cfg.valid() {
		return nil, ErrInput
	}
	k, err := r.models.GetByID(ctx, cfg.KeyID)
	if err != nil || k == nil || k.ID != cfg.KeyID || k.Key == "" || k.UserID != owner || k.TeamID != 0 || k.GroupID == nil || *k.GroupID != cfg.GroupID ||
		!k.IsActive() || k.IsExpired() || k.IsQuotaExhausted() || k.User == nil || !k.User.IsAdmin() || !k.User.IsActive() ||
		k.User.ID != owner || k.Group == nil || k.Group.ID != cfg.GroupID || k.Group.Status != service.StatusActive || len(k.RouteGroupIDs) > 0 ||
		(k.Group.ModelAllowlistEnabled() && !k.Group.ModelAllowlist.Allows(cfg.Model)) {
		return nil, ErrModel
	}
	if price := r.pricing.GetIdentifiedModelPricing(cfg.Model); price != nil &&
		(price.ContextWindow > 0 && int64(cfg.ContextTokens) > price.ContextWindow ||
			price.MaxInputTokens > 0 && int64(cfg.ContextTokens-cfg.OutputTokens) > price.MaxInputTokens ||
			price.MaxOutputTokens > 0 && int64(cfg.OutputTokens) > price.MaxOutputTokens) {
		return nil, ErrModel
	}
	return k, nil
}
