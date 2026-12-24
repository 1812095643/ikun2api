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
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	"github.com/MACOS-DO/sub4api/internal/service"
)

const coordinatorLock int64 = 7337899990784897011

type modelKeyReader interface {
	GetByID(context.Context, int64) (*service.APIKey, error)
}

type modelCatalogReader interface {
	GetAvailableModels(context.Context, *int64, string) []string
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
	catalog       modelCatalogReader
	pricing       *service.PricingService
	dashboard     *service.DashboardService
	payment       *service.PaymentService
	lotteryReview LotteryReviewer
	ledger        *agenttools.ExecutionLedger

	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	start    sync.Once
	close    sync.Once
	online   atomic.Bool
	builtin  bool
	slots    int
	limits   atomic.Pointer[RuntimeLimits]
	workGate sync.RWMutex
	workers  []*worker
	requests chan struct{}
	streams  chan struct{}
}

func Open(db *sql.DB, auth *service.AuthService, models *service.APIKeyService, catalog *service.GatewayService, pricing *service.PricingService, dash *service.DashboardService, payment *service.PaymentService, totp *service.TotpService, users *service.UserService) *Runtime {
	// 普通安装使用内置协议处理器。已指定隔离部署的站点绝不在校验失败时降级。
	dir := strings.TrimSpace(os.Getenv("AI_ASSISTANT_DATA_DIR"))
	builtin := dir == ""
	slots, days := 2, 90
	var err error
	if v := os.Getenv("AI_ASSISTANT_ACTIVE_SLOTS"); !builtin && v != "" {
		slots, err = strconv.Atoi(v)
		if err != nil {
			slots = 0
		}
	}
	if v := os.Getenv("AI_ASSISTANT_RETENTION_DAYS"); !builtin && v != "" {
		days, err = strconv.Atoi(v)
		if err != nil {
			days = 0
		}
	}
	ledger, ledgerErr := agenttools.NewExecutionLedger(db)
	if ledgerErr != nil || auth == nil || models == nil || pricing == nil || dash == nil || payment == nil || slots < 1 || slots > 2 || days < 1 || days > 90 ||
		(!builtin && (!filepath.IsAbs(dir) || !verifyMount(dir))) {
		slog.Warn("AI 助理保持关闭：未配置独立且受限的本地存储或运行参数不正确")
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// 协调器要常驻一条数据库连接；不能耗尽主站唯一的连接。
	if db.Stats().MaxOpenConnections == 1 {
		slog.Warn("AI 助理保持关闭：数据库连接池没有空余的协调器名额")
		return nil
	}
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
	storeDir := filepath.Join(dir, "data")
	if builtin {
		storeDir, err = builtinDirectory()
		if err != nil {
			discardLeader(conn)
			slog.Warn("AI 助理保持关闭：专用数据目录不可用")
			return nil
		}
	}
	s, err := openStore(ctx, storeDir)
	if err != nil {
		discardLeader(conn)
		slog.Warn("AI 助理保持关闭：不能打开专用存储")
		return nil
	}
	var enabled bool
	limits := RuntimeLimits{Slots: slots, RetentionDays: days}
	err = s.db.QueryRowContext(ctx, `SELECT enabled,COALESCE(l.slots,?),COALESCE(l.retention_days,?)
		FROM assistant_switch a LEFT JOIN runtime_limits l USING(singleton) WHERE a.singleton=1`, slots, days).
		Scan(&enabled, &limits.Slots, &limits.RetentionDays)
	if err != nil || !limits.valid(slots) || bindStore(ctx, conn, s.id) != nil {
		_ = s.db.Close()
		discardLeader(conn)
		slog.Warn("AI 助理保持关闭：站点与本地存储不匹配")
		return nil
	}
	s.publicDB = db
	lifetime, stop := context.WithCancel(context.Background())
	r := &Runtime{totp: totp, users: users, store: s, auth: auth, db: db, leader: conn, models: models, catalog: catalog, pricing: pricing, dashboard: dash, payment: payment, ledger: ledger, ctx: lifetime, cancel: stop,
		builtin: builtin, slots: slots, requests: make(chan struct{}, 16), streams: make(chan struct{}, 8), reviewCancels: map[string]context.CancelFunc{}}
	r.limits.Store(&limits)
	r.disabled.Store(!enabled)
	return r
}

// 目录不可从网页指定。只在服务自己的数据区建库，不下载或启动外部程序。
func builtinDirectory() (string, error) {
	dir, err := filepath.Abs(filepath.Join(config.ServiceDataDir(), "admin-assistant"))
	if err != nil {
		return "", err
	}
	if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return "", err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return "", ErrUnavailable
	}
	for _, file := range []string{"assistant.db", "assistant.db-journal", "assistant.db-wal", "assistant.db-shm"} {
		entry, err := os.Lstat(filepath.Join(dir, file))
		if !os.IsNotExist(err) && (err != nil || !entry.Mode().IsRegular()) {
			return "", ErrUnavailable
		}
	}
	return dir, nil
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
		if r.disabled.Load() && time.Now().Before(nextCleanup) {
			cancel()
			continue
		}
		if r.decisions.TryLock() {
			_ = r.store.expireReviews(ctx)
			r.decisions.Unlock()
		}
		if err := r.store.recover(ctx, r.db); err != nil && !errors.Is(err, context.Canceled) && time.Now().After(nextCleanup) {
			slog.Warn("AI 助理暂未完成旧租约恢复")
		}
		if time.Now().After(nextCleanup) {
			_ = r.store.cleanup(ctx, time.Duration(r.currentLimits().RetentionDays)*24*time.Hour)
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

func (r *Runtime) applyModelDefaults(cfg ModelConfig) ModelConfig {
	normalizeModelConfigLimits(&cfg)
	price := r.pricing.GetIdentifiedModelPricing(cfg.Model)
	if cfg.ContextTokens == 0 {
		if price != nil && price.ContextWindow > 0 {
			cfg.ContextTokens = int(price.ContextWindow)
		} else {
			cfg.ContextTokens = 128_000
		}
	}
	if cfg.OutputTokens == 0 {
		if price != nil && price.MaxOutputTokens > 0 {
			cfg.OutputTokens = int(price.MaxOutputTokens)
		} else {
			cfg.OutputTokens = min(8192, cfg.ContextTokens)
		}
	}
	cfg.LimitsVersion = 1
	return cfg
}
