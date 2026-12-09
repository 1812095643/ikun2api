//go:build unit

package service

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MACOS-DO/sub4api/migrations"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestClaudeWebSessionAdminPostgres(t *testing.T) {
	_, db := scopedAdminAccountTestDB(t)
	ctx := context.Background()
	_, err := db.Exec(`ALTER TABLE accounts ADD COLUMN extra JSONB NOT NULL DEFAULT '{}'`)
	require.NoError(t, err)
	for _, path := range []string{
		"285_anthropic_web.sql", "286_anthropic_web_turn_fixes.sql",
		"287_anthropic_web_turn_state_width.sql", "288_anthropic_web_session_admin.sql", "300_claude_web_idle_sessions.sql", "301_claude_web_compact_chat.sql", "302_claude_web_account_failover.sql",
	} {
		migration, err := migrations.FS.ReadFile(path)
		require.NoError(t, err)
		_, err = db.Exec(string(migration))
		require.NoError(t, err)
	}
	_, err = db.Exec(`INSERT INTO accounts(id,platform,type) VALUES (1,'anthropic','web'), (2,'anthropic','web')`)
	require.NoError(t, err)
	web := &ClaudeWebService{db: db, hashKey: []byte("qa-fixture")}
	account := &Account{ID: 1, Platform: PlatformAnthropic, Type: AccountTypeWeb}
	group := int64(16)
	scope := web.hash([]byte("42:11:16"))
	client := web.hash([]byte(scope + ":qa-session"))
	openID, busyID, foreignID := uuid.New(), uuid.New(), uuid.New()
	for _, session := range []struct {
		id      uuid.UUID
		account int64
		client  string
	}{{openID, 1, client}, {busyID, 1, ""}, {foreignID, 2, ""}} {
		_, err := db.Exec(`INSERT INTO claude_web_conversations(id,account_id,scope_hash,client_hash,config_hash,org_uuid,web_uuid,model)
			VALUES($1,$2,$3,$4,'fixture','organization',$5,'claude-opus-5-5')`, session.id, session.account, scope, session.client, uuid.New())
		require.NoError(t, err)
	}
	turnID := uuid.New()
	_, err = db.Exec(`INSERT INTO claude_web_turns(id,conversation_id,parent_uuid,request_hash,prompt_hash,state,request_id)
		VALUES($1,$2,$3,'req','prompt','unknown','fixture-turn')`, turnID, openID, claudeWebRootParent)
	require.NoError(t, err)
	sessions, total, err := web.ListAccountSessions(ctx, account, openID.String()[:8], "open", 20, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, sessions, 1)
	require.Equal(t, openID.String(), sessions[0].ID)
	require.EqualValues(t, 1, sessions[0].PendingCount)
	_, _, err = web.ListAccountSessionTurns(ctx, account, foreignID, 20, 0)
	require.ErrorIs(t, err, errClaudeWebSessionNotFound)

	release, _, err := web.conversationLease(ctx, busyID.String())
	require.NoError(t, err)
	defer release()
	got, err := web.UpdateAccountSessions(ctx, account, "verify", []uuid.UUID{openID, busyID, foreignID, openID})
	require.NoError(t, err)
	require.Equal(t, []ClaudeWebSessionActionResult{
		{ID: openID.String(), Status: "updated"}, {ID: busyID.String(), Status: "busy"}, {ID: foreignID.String(), Status: "not_found"},
	}, got)
	var requestedAt time.Time
	require.NoError(t, db.QueryRow(`SELECT verify_requested_at FROM claude_web_conversations WHERE id=$1`, openID).Scan(&requestedAt))
	require.False(t, requestedAt.IsZero())

	got, err = web.UpdateAccountSessions(ctx, account, "close", []uuid.UUID{openID, busyID})
	require.NoError(t, err)
	require.Equal(t, "updated", got[0].Status)
	require.Equal(t, "busy", got[1].Status)
	got, err = web.UpdateAccountSessions(ctx, account, "close", []uuid.UUID{openID})
	require.NoError(t, err)
	require.Equal(t, "closed", got[0].Status)
	turns, total, err := web.ListAccountSessionTurns(ctx, account, openID, 20, 0)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, turns, 1)
	require.Equal(t, turnID.String(), turns[0].ID)
	require.Equal(t, "unknown", turns[0].State)

	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/v1/messages", nil)
	c.Request.Header.Set("X-Claude-Code-Session-Id", "qa-session")
	parsed := &ParsedRequest{GroupID: &group, SessionContext: &SessionContext{APIKeyID: 11},
		Body: NewRequestBodyRef([]byte(`{"model":"claude-opus-5-5","max_tokens":32,"messages":[{"role":"user","content":"qa"}]}`))}
	_, err = web.binding(context.WithValue(ctx, claudeWebUserScopeKey{}, int64(42)), c, parsed, true)
	require.ErrorIs(t, err, errClaudeWebSessionClosed)
}
