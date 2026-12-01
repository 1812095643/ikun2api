package workspace

import (
	"context"
	"database/sql"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/internal/server/middleware"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestLotteryAnnouncementPostgresLifecycle(t *testing.T) {
	dsn := os.Getenv("IKUN_LOTTERY_TEST_DSN")
	if dsn == "" {
		t.Skip("disposable lottery PostgreSQL fixture required")
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer base.Close()
	var name string
	require.NoError(t, base.QueryRow("SELECT current_database()").Scan(&name))
	require.Equal(t, "lottery_fixture", name)
	schema := "ikun_announcement_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	_, err = base.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	t.Cleanup(func() { db.Close(); base.Exec("DROP SCHEMA " + schema + " CASCADE") })
	_, err = db.Exec(`CREATE TABLE users(id bigint PRIMARY KEY,balance numeric,created_at timestamptz,status text,deleted_at timestamptz);
 CREATE TABLE workspace_runtime(key text PRIMARY KEY,value jsonb,updated_at timestamptz DEFAULT now());
 CREATE TABLE usage_logs(user_id bigint,created_at timestamptz,actual_cost numeric);
 CREATE TABLE redeem_codes(id bigserial PRIMARY KEY,used_by bigint,status text,value numeric,type text,used_at timestamptz,code text,notes text);
 CREATE TABLE payment_orders(user_id bigint,order_type text,status text,amount numeric,paid_at timestamptz,recharge_code text);
 INSERT INTO users VALUES(8,10,now()-interval '1 day','active',NULL);`)
	require.NoError(t, err)
	for _, migration := range []string{"045_add_announcements.sql", "068_add_announcement_notify_mode.sql", "252_workspace_lottery.sql", "289_lottery_announcements.sql"} {
		body, readErr := os.ReadFile(filepath.Join("..", "..", "migrations", migration))
		require.NoError(t, readErr)
		_, err = db.Exec(string(body))
		require.NoError(t, err, migration)
	}
	h := &Handler{db: db, encryptor: lotteryFixtureEncryptor{}, admin: &workspaceIdentityAdmin{user: &service.User{ID: 8}}}
	ctx := context.Background()
	admin := actor{ID: 8, Admin: true}
	transition := func(id int64, action string, expected int) {
		t.Helper()
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest("POST", "/lottery", strings.NewReader(`{"confirm":true}`))
		c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(id, 10)}}
		c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 8})
		c.Set("workspace_admin", true)
		h.lotteryTransition(c, action)
		require.Equal(t, expected, recorder.Code, recorder.Body.String())
	}
	spec := futureEditableLottery().Spec
	deadline := time.Now().Add(48 * time.Hour)
	spec.DrawMode, spec.DrawAt = "either", &deadline
	draft, err := h.saveLotteryActivity(ctx, admin, 0, spec, "")
	require.NoError(t, err)
	transition(draft.ID, "publish", 200)
	transition(draft.ID, "publish", 200)
	var count int
	require.NoError(t, db.QueryRow("SELECT count(*) FROM announcements WHERE source_lottery_id=$1", draft.ID).Scan(&count))
	require.Equal(t, 1, count)
	var title, content, status string
	var end time.Time
	checkAnnouncement := func() {
		t.Helper()
		require.NoError(t, db.QueryRow("SELECT title,content,status,ends_at FROM announcements WHERE source_lottery_id=$1", draft.ID).Scan(&title, &content, &status, &end))
	}
	checkAnnouncement()
	require.Equal(t, "active", status)
	require.Contains(t, content, "报名")
	key, err := h.lotteryKey(ctx)
	require.NoError(t, err)
	current, err := h.loadLottery(ctx, db, draft.ID, false, key)
	require.NoError(t, err)
	spec = copyLotterySpec(current.Spec)
	spec.Title = "更新后的活动"
	deadline = deadline.Add(24 * time.Hour)
	spec.DrawAt = &deadline
	_, err = h.saveLotteryActivity(ctx, admin, draft.ID, spec, lotteryRevision(current))
	require.NoError(t, err)
	checkAnnouncement()
	require.Contains(t, title, spec.Title)
	_, _, expectedEnd := lotteryAnnouncementContent(lotteryActivity{Spec: spec}, "open", time.Now())
	require.True(t, end.Equal(*expectedEnd))
	transition(draft.ID, "cancel", 200)
	checkAnnouncement()
	require.Equal(t, "archived", status)

	// 公告写入失败时，活动发布必须在同一事务回滚。
	other, err := h.saveLotteryActivity(ctx, admin, 0, spec, "")
	require.NoError(t, err)
	_, err = db.Exec(`CREATE FUNCTION reject_announcement() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'fixture write rejection'; END $$;
 CREATE TRIGGER reject_announcement BEFORE INSERT ON announcements FOR EACH ROW EXECUTE FUNCTION reject_announcement();`)
	require.NoError(t, err)
	transition(other.ID, "publish", 500)
	require.NoError(t, db.QueryRow("SELECT status FROM workspace_lotteries WHERE id=$1", other.ID).Scan(&status))
	require.Equal(t, "draft", status)
	_, err = db.Exec("DROP TRIGGER reject_announcement ON announcements")
	require.NoError(t, err)
	transition(other.ID, "publish", 200)
	current, err = h.loadLottery(ctx, db, other.ID, false, key)
	require.NoError(t, err)
	spec = copyLotterySpec(current.Spec)
	soon := time.Now().Add(300 * time.Millisecond)
	spec.DrawAt = &soon
	_, err = h.saveLotteryActivity(ctx, admin, other.ID, spec, lotteryRevision(current))
	require.NoError(t, err)
	time.Sleep(350 * time.Millisecond)
	drawn, err := h.drawLottery(ctx, other.ID)
	require.NoError(t, err)
	require.True(t, drawn)
	require.NoError(t, db.QueryRow("SELECT content,ends_at FROM announcements WHERE source_lottery_id=$1", other.ID).Scan(&content, &end))
	require.Contains(t, content, "已开奖")
	require.Contains(t, content, "领取奖励")
	_, _, expectedEnd = lotteryAnnouncementContent(lotteryActivity{Spec: spec}, "drawn", time.Now())
	require.True(t, end.Equal(*expectedEnd))
}
