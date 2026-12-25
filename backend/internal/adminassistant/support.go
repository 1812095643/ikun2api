package adminassistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// TicketSender 仅在工单已锁定且最终校验通过后写入同一业务事务，提交后才通知收件人。
type TicketSender func(context.Context, *sql.Tx, TicketReply) (func(), error)
type TicketReply struct {
	TicketID, SourceID, Owner, Reviewer int64
	Agent, Name, Content                string
	AsAdmin                             bool
	Avatar                              []byte
	Sources                             []TicketSource
}

func (r *Runtime) ConfigureTicketSender(send TicketSender) { r.deliver = send }

type ticketJob struct {
	Ticket                                        int64  `json:"ticket_id"`
	Source                                        int64  `json:"source_message_id"`
	ID                                            string `json:"id"`
	Agent                                         string `json:"agent_id"`
	State                                         string `json:"status"`
	owner, configRev, seatRev, ticketRev, updated int64
	allowAuto                                     bool
	ticketDraft
}
type ticketDraft struct {
	// 仅在本地记录附件编号、核准问法及所选知识序号，不保存原图或模型分析。
	ImageIDs   []string       `json:"image_ids,omitempty"`
	ImageMatch string         `json:"image_match,omitempty"`
	Choices    []int          `json:"choices,omitempty"`
	Name       string         `json:"agent_name,omitempty"`
	Content    string         `json:"content,omitempty"`
	Sources    []TicketSource `json:"sources,omitempty"`
	Reason     string         `json:"reason,omitempty"`
}

func supportName(agent string, cfg ModelConfig) string {
	if name := strings.TrimSpace(cfg.Name); name != "" {
		return name
	}
	if agent == Meijiaoyang {
		return "煤胶羊"
	}
	return "蒸虾头"
}
func (r *Runtime) supportConfig(ctx context.Context, owner int64, agent string) (ModelConfig, int64, error) {
	var cfg ModelConfig
	var revision int64
	if !r.CanRun() || !isAgent(agent) || owner <= 0 {
		return cfg, 0, ErrUnavailable
	}
	err := r.store.tx(ctx, func(tx *sql.Tx) error {
		var paused bool
		if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM controls WHERE paused=1 AND agent IN ('all',?))", agent).Scan(&paused); e != nil {
			return e
		}
		if paused {
			return ErrPaused
		}
		var e error
		cfg, revision, e = loadConfig(ctx, tx, owner, agent)
		if errors.Is(e, ErrNotFound) {
			return ErrModel
		}
		return e
	})
	return cfg, revision, err
}

// SupportProfile 只提供显示身份，不把个人 Key、性格或记忆暴露给其他管理员。
func (r *Runtime) SupportProfile(ctx context.Context, owner int64, agent string) (string, bool) {
	cfg, _, err := r.supportConfig(ctx, owner, agent)
	if err == nil {
		_, err = r.key(ctx, owner, cfg)
	}
	return supportName(agent, cfg), err == nil
}

// ForgetTicket 清理本地待办，不依赖缓存清理来保证安全性，实际操作仍核对工单版本。
func (r *Runtime) ForgetTicket(ctx context.Context, ticket, beforeRevision int64) {
	if !r.Enabled() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 350*time.Millisecond)
	defer cancel()
	var id string
	if r.store.db.QueryRowContext(ctx, "DELETE FROM ticket_jobs WHERE ticket=? AND ticket_rev<? RETURNING id", ticket, beforeRevision).Scan(&id) == nil {
		r.interrupt(id, "")
	}
}

type ticketReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// 工单只能由当前最后一条用户消息触发。发送路径先独立加锁，再读取最后一条，避免等待行锁时读到旧快照。
func (j *ticketJob) question(ctx context.Context, db knowledgeReader, lock bool) (ticketQuestion, error) {
	var q ticketQuestion
	var owner, seatRev, ticketRev int64
	var agent string
	var auto bool
	query := `SELECT t.subject,t.category,t.priority,t.support_revision,s.config_owner_id,s.agent_id,s.revision,s.auto_reply_enabled
 FROM workspace_tickets t CROSS JOIN workspace_ai_support_settings s
 WHERE t.id=$1 AND NOT t.human_takeover AND t.status IN ('open','in_progress','waiting_user')
 AND s.singleton AND s.enabled AND s.config_owner_id IS NOT NULL`
	if lock {
		query += " FOR UPDATE OF t FOR SHARE OF s"
	}
	if err := db.QueryRowContext(ctx, query, j.Ticket).Scan(&q.Subject, &q.Category, &q.Priority, &ticketRev, &owner, &agent, &seatRev, &auto); err != nil {
		return q, lookup(err)
	}
	if j.seatRev != 0 && (seatRev != j.seatRev || ticketRev != j.ticketRev || owner != j.owner || agent != j.Agent) {
		return q, ErrConflict
	}
	j.seatRev, j.ticketRev, j.owner, j.Agent = seatRev, ticketRev, owner, agent
	j.allowAuto = j.allowAuto && auto
	var last int64
	var role string
	err := db.QueryRowContext(ctx, `SELECT m.id,m.author_role,substr(m.content,1,4097),
   EXISTS(SELECT 1 FROM workspace_ticket_images i WHERE i.ticket_id=m.ticket_id AND i.message_id=m.id),
   EXISTS(SELECT 1 FROM workspace_ticket_messages a JOIN workspace_ticket_messages u ON u.id=a.ai_source_id
     WHERE a.ticket_id=m.ticket_id AND a.author_role='ai_agent' AND u.ticket_id=m.ticket_id AND lower(trim(u.content))=lower(trim(m.content)))
 FROM workspace_ticket_messages m WHERE m.ticket_id=$1 ORDER BY m.id DESC LIMIT 1`, j.Ticket).Scan(&last, &role, &q.Text, &q.HasImage, &q.Repeated)
	if err != nil {
		return q, lookup(err)
	}
	if last != j.Source || role != "user" {
		return q, ErrConflict
	}
	if q.HasImage && imageCaption(q.Text) {
		// 不能把两张不同截图都当作重复的空消息。发送前再按同一工单已经发过的答案判重。
		q.Repeated = false
	}
	if len(j.ImageIDs) > 0 || j.State == "draft" || j.State == "sending" {
		if q.HasImage != (len(j.ImageIDs) > 0) {
			return q, ErrConflict
		}
		if q.HasImage {
			if err := j.verifyImages(ctx, db, lock); err != nil {
				return q, err
			}
			q.ImageIssue = j.ImageMatch
		}
	}
	return q, nil
}

func (r *Runtime) QueueTicket(ctx context.Context, ticket, source int64, fromUser bool) error {
	if !r.CanRun() || r.deliver == nil {
		return ErrUnavailable
	}
	j := ticketJob{Ticket: ticket, Source: source, allowAuto: fromUser}
	if _, err := j.question(ctx, r.db, false); err != nil {
		return err
	}
	_, rev, err := r.supportConfig(ctx, j.owner, j.Agent)
	if err != nil {
		return err
	}
	return r.store.tx(ctx, func(tx *sql.Tx) error {
		if err := requireAssistantEnabled(ctx, tx); err != nil {
			return err
		}
		if err := r.store.admit(ctx, tx); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM ticket_jobs WHERE state IN ('queued','working')").Scan(&count); err != nil {
			return err
		}
		if count >= maxQueue {
			return ErrQueue
		}
		// 只保留每张工单的最新作业；重复事件不重新扣预算。人工重试永远不走自动发送。
		_, err := tx.ExecContext(ctx, `INSERT INTO ticket_jobs(ticket,source,id,agent,owner,config_rev,seat_rev,ticket_rev,allow_auto,state,updated)
    VALUES(?,?,?,?,?,?,?,?,?,'queued',?) ON CONFLICT(ticket) DO UPDATE SET source=excluded.source,id=excluded.id,agent=excluded.agent,
    owner=excluded.owner,config_rev=excluded.config_rev,seat_rev=excluded.seat_rev,ticket_rev=excluded.ticket_rev,
    allow_auto=excluded.allow_auto,state='queued',result='',updated=excluded.updated
    WHERE ticket_jobs.source<excluded.source OR (ticket_jobs.source=excluded.source AND NOT ? AND
     (ticket_jobs.state='manual' OR ticket_jobs.config_rev<>excluded.config_rev OR ticket_jobs.seat_rev<>excluded.seat_rev OR ticket_jobs.ticket_rev<>excluded.ticket_rev))`,
			ticket, source, uuid.NewString(), j.Agent, j.owner, rev, j.seatRev, j.ticketRev, j.allowAuto, nowMS(), fromUser)
		return err
	})
}

const ticketFields = "ticket,source,id,agent,owner,config_rev,seat_rev,ticket_rev,allow_auto,state,result,updated"

func readJob(row *sql.Row) (j ticketJob, err error) {
	var result string
	err = row.Scan(&j.Ticket, &j.Source, &j.ID, &j.Agent, &j.owner, &j.configRev, &j.seatRev, &j.ticketRev, &j.allowAuto, &j.State, &result, &j.updated)
	if err == nil && result != "" {
		if j.State == "manual" {
			j.Reason = result
		} else {
			err = json.Unmarshal([]byte(result), &j.ticketDraft)
		}
	}
	return
}

func (r *Runtime) ticketStatus(ctx context.Context, ticket, source int64) (*ticketJob, error) {
	j, err := readJob(r.store.db.QueryRowContext(ctx, "SELECT "+ticketFields+" FROM ticket_jobs WHERE ticket=? AND source=?", ticket, source))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err = j.question(ctx, r.db, false); err != nil {
		if errors.Is(err, errSupportImageChanged) && j.State == "draft" {
			j.State = "manual"
			j.ticketDraft = ticketDraft{Reason: err.Error()}
			r.markManual(j, j.Reason)
			return &j, nil
		}
		if errors.Is(err, ErrConflict) || errors.Is(err, ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	if _, rev, e := r.supportConfig(ctx, j.owner, j.Agent); e != nil || rev != j.configRev {
		return nil, e
	}
	if j.State == "sending" {
		j.ticketDraft = ticketDraft{}
	}
	if j.State == "draft" {
		if err = j.verifySources(ctx, r.db); err != nil {
			if !errors.Is(err, ErrConflict) {
				return nil, err
			}
			j.State = "manual"
			j.ticketDraft = ticketDraft{Reason: "知识已更新或撤回，请重新生成"}
			r.markManual(j, j.Reason)
		}
	}
	return &j, nil
}

func (j ticketJob) verifySources(ctx context.Context, db ticketReader) error {
	if len(j.Sources) == 0 || len(j.Sources) > 3 {
		return ErrConflict
	}
	for _, src := range j.Sources {
		if strings.HasPrefix(src.ID, "guide:") {
			if !knownGuide(src) {
				return ErrConflict
			}
			continue
		}
		var valid bool
		if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM workspace_ai_support_knowledge WHERE id=$1 AND revision=$2 AND status='published')", src.ID, src.Version).Scan(&valid); err != nil {
			return err
		}
		if !valid {
			return ErrConflict
		}
	}
	return nil
}

// 新增、撤回或调整候选顺序均使旧选择失效，不能让同一序号指向另一条答复。
func (j ticketJob) automaticContent(ctx context.Context, db knowledgeReader, question ticketQuestion) (string, error) {
	if !j.allowAuto {
		return "", ErrConflict
	}
	matches, err := question.matches(ctx, db)
	if err != nil {
		return "", err
	}
	if len(matches) != len(j.Sources) {
		return "", ErrConflict
	}
	for i, item := range matches {
		if item.TicketSource != j.Sources[i] {
			return "", ErrConflict
		}
	}
	content := question.autoAnswer(matches, j.Choices...)
	if content == "" || content != j.Content {
		return "", ErrConflict
	}
	if err = j.checkPreviousAnswer(ctx, db, content); err != nil {
		return "", err
	}
	return content, nil
}

func (r *Runtime) markManual(j ticketJob, reason string) {
	ctx, cancel := context.WithTimeout(r.ctx, 2*time.Second)
	defer cancel()
	_, _ = r.store.db.ExecContext(ctx, "UPDATE ticket_jobs SET state='manual',result=?,updated=? WHERE id=? AND state IN ('working','draft','sending')", reason, nowMS(), j.ID)
}

func (r *Runtime) sendTicket(ctx context.Context, ticket, source int64, id string, session *Session, content string, asAdmin bool) error {
	if !r.CanRun() || r.deliver == nil || !validID(id) {
		return ErrUnavailable
	}
	if !r.decisions.TryLock() {
		return ErrBusy
	}
	defer r.decisions.Unlock()
	state := "draft"
	if session == nil {
		state = "sending"
	}
	j, err := readJob(r.store.db.QueryRowContext(ctx, "SELECT "+ticketFields+" FROM ticket_jobs WHERE ticket=? AND source=? AND id=? AND state=?", ticket, source, id, state))
	if err != nil {
		return ErrConflict
	}
	cfg, rev, err := r.supportConfig(ctx, j.owner, j.Agent)
	if err != nil || j.configRev != rev || j.Name != supportName(j.Agent, cfg) {
		return ErrConflict
	}
	if _, err = r.key(ctx, j.owner, cfg); err != nil {
		return err
	}
	reply := TicketReply{TicketID: ticket, SourceID: source, Owner: j.owner, Agent: j.Agent, Name: j.Name, AsAdmin: asAdmin, Sources: j.Sources}
	if session != nil {
		if err = session.check(ctx, r.auth); err != nil {
			return err
		}
		reply.Reviewer = session.UserID
		reply.Content = strings.TrimSpace(content)
		if !validText(reply.Content, maxReply, false) {
			return ErrInput
		}
	} else if asAdmin || !j.allowAuto {
		return ErrConflict
	}
	if !asAdmin && cfg.Avatar != "" {
		if err = r.store.db.QueryRowContext(ctx, "SELECT image FROM avatars WHERE id=? AND owner=?", cfg.Avatar, j.owner).Scan(&reply.Avatar); err != nil {
			return ErrConflict
		}
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	question, err := j.question(ctx, tx, true)
	if err != nil || question.riskReason() != "" {
		return ErrConflict
	}
	// 防止复核至提交之间插入冲突答案或撤回知识；只在最终写入的小事务里加锁。
	if _, err = tx.ExecContext(ctx, "LOCK TABLE workspace_ai_support_knowledge IN SHARE MODE"); err != nil {
		return err
	}
	if err = j.verifySources(ctx, tx); err != nil {
		return err
	}
	if session == nil {
		reply.Content, err = j.automaticContent(ctx, tx, question)
		if err != nil {
			return err
		}
		if len(j.Choices) > 0 {
			reply.Sources = nil
			for _, number := range j.Choices {
				reply.Sources = append(reply.Sources, j.Sources[number-1])
			}
		}
	}
	if !r.CanRun() {
		return ErrUnavailable
	}
	// 等待数据库锁期间管理员可能已经登出；发送前再次核验，自动路径不借用管理员会话。
	if session != nil {
		if err = session.check(ctx, r.auth); err != nil {
			return err
		}
	}
	notify, err := r.deliver(ctx, tx, reply)
	if err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	// 业务库的唯一键是最终凭证；进程退出或本地缓存清理未完成也不能重发。
	_, _ = r.store.db.ExecContext(ctx, "DELETE FROM ticket_jobs WHERE id=?", j.ID)
	if notify != nil {
		notify()
	}
	return nil
}
