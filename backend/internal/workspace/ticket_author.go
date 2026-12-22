package workspace

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"strconv"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/adminassistant"
	"github.com/gin-gonic/gin"
	"golang.org/x/image/draw"
)

// 只使用本地上传的图片，不向外站发起请求，也不让外部 URL 跟踪查看工单的用户。
func inlineAvatar(raw string) []byte {
	head, data, ok := strings.Cut(raw, ",")
	if !ok || len(data) > 1<<20 {
		return nil
	}
	switch strings.ToLower(head) {
	case "data:image/png;base64", "data:image/webp;base64", "data:image/jpeg;base64", "data:image/jpg;base64":
	default:
		return nil
	}
	blob, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(blob))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 2048 || cfg.Height > 2048 {
		return nil
	}
	src, _, err := image.Decode(bytes.NewReader(blob))
	if err != nil {
		return nil
	}
	out := image.NewRGBA(image.Rect(0, 0, 128, 128))
	size := min(cfg.Width, cfg.Height)
	x, y := (cfg.Width-size)/2, (cfg.Height-size)/2
	draw.ApproxBiLinear.Scale(out, out.Bounds(), src, image.Rect(x, y, x+size, y+size), draw.Src, nil)
	var buf bytes.Buffer
	if png.Encode(&buf, out) != nil {
		return nil
	}
	return buf.Bytes()
}

func snapshotAvatar(ctx context.Context, tx *sql.Tx, pic []byte) (any, error) {
	if len(pic) == 0 || len(pic) > 256<<10 {
		return nil, nil
	}
	sum := sha256.Sum256(pic)
	id := hex.EncodeToString(sum[:])
	var found bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM workspace_ticket_avatars WHERE id=$1)", id).Scan(&found); err != nil {
		return nil, err
	}
	if found {
		return id, nil
	}
	// 头像去重且限制快照总量；容量不足回退到默认图标，不阻止人工回复。
	res, err := tx.ExecContext(ctx, `INSERT INTO workspace_ticket_avatars(id,slot,data)
 SELECT $1,i,$2 FROM generate_series(1,512) AS i WHERE NOT EXISTS(
  SELECT 1 FROM workspace_ticket_avatars WHERE slot=i) ORDER BY i LIMIT 1 ON CONFLICT DO NOTHING`, id, pic)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, nil
	}
	return id, nil
}

func adminSignature(ctx context.Context, tx *sql.Tx, user int64) (string, []byte, error) {
	var name string
	var raw sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT CASE WHEN s.admin_identity_mode='team' THEN s.team_name ELSE COALESCE(NULLIF(trim(u.username),''),'管理员') END,
  CASE WHEN s.admin_identity_mode='team' THEN (SELECT left(value,1048610) FROM settings WHERE key='site_logo')
  ELSE (SELECT left(url,1048610) FROM user_avatars WHERE user_id=u.id) END
  FROM workspace_ai_support_settings s JOIN users u ON u.id=$1
  WHERE s.singleton AND u.role='admin' AND u.status='active' AND u.deleted_at IS NULL`, user).Scan(&name, &raw)
	if err != nil {
		return "", nil, err
	}
	return name, inlineAvatar(raw.String), nil
}

// 审稿、自动回复、本人回复和主动通知都由这里确定最终署名。业务记录与来源凭证在一个事务内落库。
func writeSupportMessage(ctx context.Context, tx *sql.Tx, reply adminassistant.TicketReply) (int64, string, error) {
	var err error
	role, name, author := "ai_agent", reply.Name, int64(0)
	if reply.AsAdmin {
		role, author = "admin", reply.Reviewer
		name, reply.Avatar, err = adminSignature(ctx, tx, author)
		if err != nil {
			return 0, "", err
		}
	}
	avatarID, err := snapshotAvatar(ctx, tx, reply.Avatar)
	if err != nil {
		return 0, "", err
	}
	var source, reviewed, owner, refs any
	if reply.SourceID > 0 {
		source, owner = reply.SourceID, reply.Owner
		if reply.Reviewer > 0 {
			reviewed = reply.Reviewer
		}
		data, err := json.Marshal(reply.Sources)
		if err != nil {
			return 0, "", err
		}
		refs = string(data)
	}
	var messageID int64
	err = tx.QueryRowContext(ctx, `INSERT INTO workspace_ticket_messages(ticket_id,author_id,author_role,author_name,author_display_name,
 author_agent_id,author_avatar_id,ai_source_id,ai_reviewed_by,ai_config_owner,ai_sources,content,created_at)
 VALUES($1,$2,$3,$4,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,clock_timestamp()) RETURNING id`,
		reply.TicketID, author, role, name, reply.Agent, avatarID, source, reviewed, owner, refs, reply.Content).Scan(&messageID)
	return messageID, name, err
}

func writeHumanMessage(ctx context.Context, tx *sql.Tx, id int64, a actor, content string) (int64, string, error) {
	return writeSupportMessage(ctx, tx, adminassistant.TicketReply{TicketID: id, Content: content, Reviewer: a.ID, AsAdmin: true})
}

func updateAfterReply(ctx context.Context, tx *sql.Tx, id int64, next string, human bool) error {
	_, err := tx.ExecContext(ctx, `UPDATE workspace_tickets SET status=$2,updated_at=clock_timestamp(),
 human_takeover=human_takeover OR $3,support_revision=support_revision+1,
 ended_at=CASE WHEN $2 IN ('open','in_progress','waiting_user') THEN NULL ELSE ended_at END WHERE id=$1`, id, next, human)
	return err
}

func (h *Handler) sendAssistantTicket(ctx context.Context, tx *sql.Tx, reply adminassistant.TicketReply) (func(), error) {
	var subject, email string
	if err := tx.QueryRowContext(ctx, "SELECT subject,user_email FROM workspace_tickets WHERE id=$1", reply.TicketID).Scan(&subject, &email); err != nil {
		return nil, err
	}
	_, name, err := writeSupportMessage(ctx, tx, reply)
	if err != nil {
		return nil, err
	}
	if err = updateAfterReply(ctx, tx, reply.TicketID, "waiting_user", reply.AsAdmin); err != nil {
		return nil, err
	}
	if !reply.AsAdmin {
		name += " · AI 坐席"
	}
	return func() {
		h.notifyTicket(actor{Admin: true, Name: name}, reply.TicketID, "工单回复："+subject, reply.Content, email)
	}, nil
}

func (h *Handler) ticketMessageAvatar(c *gin.Context) {
	a, err := h.identity(c)
	if err != nil {
		fail(c, err)
		return
	}
	id, err := positiveID(c)
	if err != nil {
		fail(c, err)
		return
	}
	mid, err := strconv.ParseInt(c.Param("message"), 10, 64)
	if err != nil || mid < 1 {
		fail(c, notFound())
		return
	}
	var pic []byte
	err = h.db.QueryRowContext(c.Request.Context(), `SELECT a.data FROM workspace_ticket_messages m
 JOIN workspace_tickets t ON t.id=m.ticket_id JOIN workspace_ticket_avatars a ON a.id=m.author_avatar_id
 WHERE t.id=$1 AND m.id=$2 AND ($3 OR t.user_id=$4)`, id, mid, a.Admin, a.ID).Scan(&pic)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Cache-Control", "private, no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "image/png", pic)
}
