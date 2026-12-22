package adminassistant

import (
	"encoding/json"
	"github.com/MACOS-DO/sub4api/internal/agenttools"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestExternalApprovalOnlyShowsSafeAnnouncementSnapshot(t *testing.T) {
	now := time.Now()
	base := Review{Tool: "admin_announcement_publish", Expires: now.Add(time.Minute).UnixMilli(), Preview: map[string]any{"标题": "计划维护", "正文": "服务将于 2026-12-24 02:00 短暂维护。", "提醒方式": "静默"}}
	require.True(t, imApproval(base))
	newCase := func() Review {
		return Review{Tool: base.Tool, Expires: base.Expires, Preview: map[string]any{"标题": "计划维护", "正文": "服务将于 2026-12-24 02:00 短暂维护。", "提醒方式": "静默"}}
	}
	cases := []Review{newCase(), newCase(), newCase(), newCase(), newCase(), newCase(), newCase()}
	cases[0].Tool = "admin_downstream_discount"
	cases[1].Expires = now.Add(-time.Second).UnixMilli()
	cases[2].StepUp = true
	cases[3].Preview["正文"] = "访问 https://internal.example"
	cases[4].Preview["正文"] = "管理员 token abcdefghijklmnopqrstuvwxyz"
	cases[5].Preview["提醒方式"] = "未知方式"
	cases[6].Preview["正文"] = "凭据 123456789"
	cases = append(cases, newCase())
	cases[len(cases)-1].Preview["正文"] = "[跳转](/admin)"
	for _, card := range cases {
		require.False(t, imApproval(card))
	}
}

func TestExternalToolPolicyNeverOffersBalanceOrBulkWrites(t *testing.T) {
	s, owner, room := testStore(t)
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, "UPDATE assistant_switch SET enabled=1 WHERE singleton=1")
	require.NoError(t, err)
	options := imOptions{Channel: "chat", Room: room, Mode: "request", Agent: Meijiaoyang, Minutes: 30}
	raw, err := json.Marshal(options)
	require.NoError(t, err)
	binding := uuid.NewString()
	_, err = s.db.ExecContext(ctx, `INSERT INTO im_bindings
 (id,owner,channel,stamp,platform,room,options,session_id,token_version,expires,deadline,active,created,sender,chat,challenge)
 VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, binding, owner.UserID, "chat", "1:1", "feishu_app", room, string(raw), owner.ID, owner.Version,
		owner.ExpiresAt.UnixMilli(), owner.ExpiresAt.UnixMilli(), true, nowMS(), "open-id", "open-chat", "unused")
	require.NoError(t, err)
	r := &Runtime{store: s}
	l := lease{session: Session{UserID: owner.UserID, ID: owner.ID, Version: owner.Version, ExpiresAt: owner.ExpiresAt, binding: binding}}
	for _, name := range []string{"admin_dashboard_stats", "admin_payment_dashboard"} {
		spec, ok := agenttools.Find(name)
		require.True(t, ok)
		require.True(t, r.imCanUse(ctx, spec, l))
	}
	for _, name := range []string{"admin_downstream_discount", "admin_announcement_publish", "admin_lottery_publish", "admin_settings_update"} {
		spec, ok := agenttools.Find(name)
		if ok {
			require.False(t, r.imCanUse(ctx, spec, l), name)
		}
	}
}

func TestChangingChannelRevokesPrivateBindingAndStopsItsQueuedTask(t *testing.T) {
	s, owner, room := testStore(t)
	ctx := t.Context()
	_, err := s.db.ExecContext(ctx, "UPDATE assistant_switch SET enabled=1 WHERE singleton=1")
	require.NoError(t, err)
	binding := uuid.NewString()
	options, err := json.Marshal(imOptions{Channel: "channel", Room: room, Mode: "request", Agent: Meijiaoyang, Minutes: 30})
	require.NoError(t, err)
	_, err = s.db.ExecContext(ctx, `INSERT INTO im_bindings
		(id,owner,channel,stamp,platform,room,options,session_id,token_version,expires,deadline,active,created,sender,chat,challenge)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, binding, owner.UserID, "channel", "1:1", "feishu_app", room, string(options),
		owner.ID, owner.Version, owner.ExpiresAt.UnixMilli(), owner.ExpiresAt.UnixMilli(), true, nowMS(), "sender", "chat", "")
	require.NoError(t, err)
	private := owner
	private.binding = binding
	task, err := s.dispatch(ctx, private, room, Dispatch{RequestID: uuid.NewString(), Text: "查询今日流水", Agents: []string{Meijiaoyang}})
	require.NoError(t, err)
	r := &Runtime{store: s}
	require.NoError(t, r.ChangeIMChannel(ctx, "channel", func() error { return nil }))
	var state string
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT state FROM runs WHERE task=? AND agent=?", task.ID, Meijiaoyang).Scan(&state))
	require.Equal(t, "stopped", state)
	var exists bool
	require.NoError(t, s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM im_bindings WHERE id=?)", binding).Scan(&exists))
	require.False(t, exists)
}
