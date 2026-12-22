package adminassistant

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/monitoring/detectors"
	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/MACOS-DO/sub4api/internal/monitoring/incidents"
	"github.com/MACOS-DO/sub4api/internal/monitoring/notify"
	dbstore "github.com/MACOS-DO/sub4api/internal/monitoring/store"
	"github.com/MACOS-DO/sub4api/internal/repository"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type localReportTransport struct {
	bodies   []string
	throttle bool
	rejected string
}

func (l *localReportTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	if l.throttle {
		l.throttle = false
		l.rejected = string(body)
		return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	}
	l.bodies = append(l.bodies, string(body))
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
}

// 只在本机预览库的临时 schema 运行，平台请求截止到本地传输层。
func TestActiveReportPostgres(t *testing.T) {
	db := localLedger(t)
	ctx := t.Context()
	for _, file := range []string{"282_ops_monitor_embedded.sql", "284_ops_monitor_incident_requests.sql"} {
		body, err := os.ReadFile("../../migrations/" + file)
		require.NoError(t, err)
		_, err = db.Exec(string(body))
		require.NoError(t, err)
	}
	s, _, room := testStore(t)
	cipher, err := repository.NewAESEncryptor(&config.Config{Totp: config.TotpConfig{EncryptionKey: strings.Repeat("01", 32)}})
	require.NoError(t, err)
	httpLog := &localReportTransport{}
	center := &notify.Center{Store: dbstore.New(db), Sender: &notify.Sender{Client: &http.Client{Transport: httpLog}}, Cipher: cipher}
	m := incidents.Manager{Store: center.Store}
	ch := domain.ChannelInput{Channel: domain.Channel{ID: "boss", Kind: "webhook", Name: "值班通知", Enabled: true, Settings: map[string]string{"allow_reports": "true"}}, Secrets: map[string]string{"webhook": "https://example.test/never-send"}, Targets: []domain.Target{{ID: "duty", Address: "group", Enabled: true, Name: "值班"}}}
	require.NoError(t, center.Store.SaveChannel(ctx, ch, "1", cipher))
	cfg := domain.DefaultConfig()
	cfg.Actor = "1"
	cfg.Shadow = false
	cfg.Policies = []domain.NotificationPolicy{{ID: "ops", Name: "值班", Enabled: true, Rules: []string{"U04"}, TargetIDs: []string{"duty"}}}
	r := &Runtime{store: s, db: db, ctx: ctx, models: localKeyReader{}, slots: 2}
	r.online.Store(true)
	r.ConfigureReports(center, func() bool { return true })
	rounds := 0
	w := &worker{r: r, name: Meijiaoyang, dial: launchPi(t), gateway: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		if strings.Contains(string(raw), "INJECT") || strings.Contains(string(raw), "team_status") {
			t.Error("汇报不应接收原始文本或群聊工具")
		}
		rounds++
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: "+`{"id":"local","model":"offline","choices":[{"index":0,"delta":{"role":"assistant","content":"records"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	})}
	normal := notify.Worker{Center: center}
	for ix, mode := range []string{"both", "normal", "off", "agent", "both"} {
		paused := ix == 4
		if paused {
			require.NoError(t, s.control(ctx, "reports", true))
		}
		rule := cfg.Rule("U04")
		rule.Mode, rule.Enabled = mode, true
		rule.Report = &domain.ReportPolicy{Agent: Meijiaoyang, Room: room, Owner: 987, Targets: []string{"duty"}}
		cfg.Rules["U04"] = rule
		cfg.RequestID = uuid.NewString()
		require.NoError(t, m.Configure(ctx, cfg, cfg.Version))
		cfg, err = center.Store.Config(ctx)
		require.NoError(t, err)
		if rule.Reporting() {
			require.EqualValues(t, 1, cfg.Rule("U04").Report.Owner)
		}
		at := time.Now().UTC()
		rows := []domain.Observation{}
		for n := 0; n < 40; n++ {
			o := domain.Observation{Source: "gateway", Kind: "request.finished", Site: cfg.Site, RequestID: fmt.Sprint(n), AccountID: int64(11 + ix), Quality: domain.Fresh, Outcome: "success", OccurredAt: at.Truncate(time.Minute).Add(-2 * time.Minute)}
			if n < 20 {
				o.OccurredAt = o.OccurredAt.Add(-5 * time.Minute)
			}
			if n >= 30 {
				o.Kind = "attempt.failed"
				o.UpstreamStatus = 429
				rows = append(rows, o)
			}
			rows = append(rows, o)
		}
		var incident string
		for _, f := range detectors.Evaluate(rows, at, cfg) {
			if f.Rule != "U04" {
				continue
			}
			require.Equal(t, 20, f.Rate.Requests)
			require.Equal(t, 10, f.Rate.Failed)
			require.Equal(t, 20, f.Rate.Previous)
			f.Explanation.Conclusion = "INJECT"
			require.NoError(t, m.Apply(ctx, f, cfg, at))
			require.NoError(t, m.Apply(ctx, f, cfg, at))
			i, e := center.Store.Incident(ctx, fmt.Sprintf("%s:v%d", f.Fingerprint, f.RuleVersion))
			require.NoError(t, e)
			require.NotNil(t, i)
			incident = i.ID
		}
		require.NotEmpty(t, incident)
		if ix == 0 {
			// 原有通知处于待发送，执行增量迁移后密文和目标不应变化，旧任务也只能投递一次。
			var prior, current string
			const fetchSecret = "SELECT secret_ciphertext FROM ops_monitor_channels WHERE id='boss'"
			require.NoError(t, db.QueryRow(fetchSecret).Scan(&prior))
			patch, e := os.ReadFile("../../migrations/318_notification_report_queue.sql")
			require.NoError(t, e)
			_, e = db.Exec(string(patch))
			require.NoError(t, e)
			require.NoError(t, db.QueryRow(fetchSecret).Scan(&current))
			require.NotEmpty(t, current)
			require.True(t, prior == current)
		}
		before := len(httpLog.bodies)
		require.NoError(t, normal.Tick(ctx, time.Now()))
		require.NoError(t, normal.Tick(ctx, time.Now()))
		expected := before
		if rule.Ordinary() {
			expected++
		}
		require.Len(t, httpLog.bodies, expected)
		require.False(t, w.workReport(Zhengxiatou))
		require.Equal(t, rule.Reporting(), w.workReport(Meijiaoyang))
		require.False(t, w.workReport(Meijiaoyang))
		identity := func(c context.Context, d domain.Delivery, owner int64) (string, string, bool) {
			_, _, e := r.reportConfig(c, d, owner)
			return "煤胶羊", "站长", e == nil
		}
		httpLog.throttle = ix == 0
		require.NoError(t, center.SendSummary(ctx, identity))
		if ix == 0 {
			require.NotEmpty(t, httpLog.rejected)
			_, err = db.Exec("UPDATE ops_monitor_notification_outbox SET next_attempt=0 WHERE kind='agent_summary' AND state='report_pending'")
			require.NoError(t, err)
			require.NoError(t, center.SendSummary(ctx, identity))
			require.Equal(t, httpLog.rejected, httpLog.bodies[len(httpLog.bodies)-1])
		}
		require.NoError(t, center.SendSummary(ctx, identity))
		if rule.Reporting() && !paused {
			expected++
			log, e := center.Store.DeliveryPage(ctx, incident, "", "", 10)
			require.NoError(t, e)
			require.Len(t, httpLog.bodies, expected, "投递详情 %+v", log)
			summary := httpLog.bodies[expected-1]
			for _, token := range []string{"50.00%", "429", "站长", "煤胶羊", incident, "20 次请求", "agent_summary"} {
				require.Contains(t, summary, token)
			}
			require.NotContains(t, summary, "INJECT")
			snap, _, e := s.read(ctx, 1, room, -1)
			require.NoError(t, e)
			require.NotNil(t, snap)
			require.NotEmpty(t, snap.Tasks)
			require.NotNil(t, snap.Tasks[0].Report)
			require.Equal(t, "completed", snap.Tasks[0].Runs[0].State)
		}
		require.Len(t, httpLog.bodies, expected)
	}
	require.Equal(t, 2, rounds)
	// 不允许停用后有引用的渠道被删除；独立、未引用的渠道则允许正常删除。
	unused := domain.ChannelInput{Channel: domain.Channel{ID: "unused", Kind: "email", Name: "未使用"}}
	require.NoError(t, center.Store.SaveChannel(ctx, unused, "1", cipher))
	require.NoError(t, center.Store.DeleteChannel(ctx, unused.ID, "1", 1))
	require.Error(t, center.Store.DeleteChannel(ctx, ch.ID, "1", 1))
	ch.Targets = nil
	ch.Revision = 1
	require.ErrorContains(t, center.Store.SaveChannel(ctx, ch, "1", cipher), "关联规则")
}
