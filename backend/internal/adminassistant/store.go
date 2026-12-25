package adminassistant

import (
	"context"
	"crypto/sha256"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

//go:embed schema.sql
var schema string

type store struct {
	publicDB *sql.DB
	db       *sql.DB
	dir      string
	id       string
	memoryMu sync.Mutex
}

func openStore(ctx context.Context, dir string) (*store, error) {
	// 单连接和立即写事务用于有序事件、发件去重及全局槽位分配；不使用跨节点共享文件。
	path := filepath.ToSlash(filepath.Join(dir, "assistant.db"))
	if volume := filepath.VolumeName(dir); volume != "" {
		path = "/" + path
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_txlock=immediate&_pragma=foreign_keys(1)&_pragma=busy_timeout(1500)&_pragma=journal_mode(DELETE)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-4096)&_pragma=max_page_count(262144)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &store{db: db, dir: dir}
	// 校验实际生效的页大小和页数上限，避免已有库或不同 SQLite 构建放大容量。
	var pageSize, maxPages int64
	if db.QueryRowContext(ctx, "PRAGMA page_size").Scan(&pageSize) != nil ||
		db.QueryRowContext(ctx, "PRAGMA max_page_count").Scan(&maxPages) != nil ||
		pageSize <= 0 || maxPages <= 0 || maxPages > (1<<30)/pageSize {
		_ = db.Close()
		return nil, ErrCapacity
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, schema); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "INSERT OR IGNORE INTO identity VALUES(1,?)", uuid.NewString()); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, "SELECT store_id FROM identity WHERE singleton=1").Scan(&s.id)
	})
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *store) tx(ctx context.Context, action func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = action(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func lookup(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func scanConversation(row interface{ Scan(...any) error }, c *Conversation) error {
	return lookup(row.Scan(&c.ID, &c.Title, &c.Seq, &c.Updated))
}

func conversation(ctx context.Context, tx *sql.Tx, owner int64, id string) (c Conversation, err error) {
	err = scanConversation(tx.QueryRowContext(ctx, "SELECT id,title,seq,updated FROM conversations WHERE id=? AND owner=?", id, owner), &c)
	return
}

func collect[T any](rows *sql.Rows, err error, scan func(*sql.Rows, *T) error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []T{}
	for rows.Next() {
		var item T
		if err = scan(rows, &item); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func (s *store) conversations(ctx context.Context, owner int64) ([]Conversation, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id,title,seq,updated FROM conversations WHERE owner=? ORDER BY updated DESC LIMIT 50", owner)
	return collect(rows, err, func(r *sql.Rows, c *Conversation) error { return scanConversation(r, c) })
}

func (s *store) create(ctx context.Context, owner int64, title string) (Conversation, error) {
	c := Conversation{ID: uuid.NewString(), Title: strings.TrimSpace(title), Updated: nowMS()}
	if !validText(c.Title, 240, false) {
		return c, ErrInput
	}
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if err := s.admit(ctx, tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO conversations(id,owner,title,updated) VALUES(?,?,?,?)", c.ID, owner, c.Title, c.Updated)
		return err
	})
	return c, err
}

func (s *store) renameConversation(ctx context.Context, owner int64, id, title string) error {
	title = strings.TrimSpace(title)
	if !validID(id) || !validText(title, 240, false) {
		return ErrInput
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "UPDATE conversations SET title=?,updated=? WHERE id=? AND owner=?", title, nowMS(), id, owner)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrNotFound
		}
		return emit(ctx, tx, id, "conversation", map[string]string{"title": title})
	})
}

func (s *store) deleteConversation(ctx context.Context, owner int64, id string) error {
	if !validID(id) {
		return ErrInput
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := conversation(ctx, tx, owner, id); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM tasks t JOIN runs r ON r.task=t.id
			WHERE t.conversation=? AND r.state IN ('queued','running','waiting_input','paused_auth','review_required')
		)`, id).Scan(&active); err != nil {
			return err
		}
		if active {
			return ErrBusy
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM im_outbox WHERE task IN (
			SELECT id FROM tasks WHERE conversation=?
		)`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM im_inbox WHERE binding IN (
			SELECT id FROM im_bindings WHERE room=?
		)`, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM conversations WHERE id=? AND owner=?", id, owner)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrNotFound
		}
		return nil
	})
}

func emit(ctx context.Context, tx *sql.Tx, id, kind string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(raw) > maxResult {
		return ErrCapacity
	}
	var seq int64
	if err = tx.QueryRowContext(ctx, "UPDATE conversations SET seq=seq+1,updated=? WHERE id=? RETURNING seq", nowMS(), id).Scan(&seq); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO events VALUES(?,?,?,?)", id, seq, kind, string(raw)); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM events WHERE conversation=? AND seq<=?", id, seq-maxEvents)
	return err
}

func addMessage(ctx context.Context, tx *sql.Tx, id, task, agent, text string) error {
	m := Message{TaskID: task, Agent: agent, Text: text, Created: nowMS()}
	if err := tx.QueryRowContext(ctx, "INSERT INTO messages(conversation,task,agent,text,created) VALUES(?,?,?,?,?) RETURNING pos", id, task, agent, text, m.Created).Scan(&m.Pos); err != nil {
		return err
	}
	return emit(ctx, tx, id, "message", m)
}

func loadTask(ctx context.Context, tx *sql.Tx, id string) (Task, error) {
	var task Task
	err := tx.QueryRowContext(ctx, `SELECT id,conversation,created,COALESCE((SELECT platform FROM im_origins WHERE task=tasks.id),'') FROM tasks WHERE id=?`, id).Scan(&task.ID, &task.Conversation, &task.Created, &task.Platform)
	if err != nil {
		return task, lookup(err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT r.agent,r.state,r.phase,r.question,r.draft,r.detail,r.updated,
        COALESCE(json_extract(r.config,'$.name'),''), COALESCE(json_extract(r.config,'$.avatar'),''), COALESCE(v.card,'')
        FROM runs r LEFT JOIN reviews v ON v.task=r.task AND v.agent=r.agent AND r.phase IN ('approval','confirming') WHERE r.task=? ORDER BY r.agent`, id)
	task.Runs, err = collect(rows, err, func(r *sql.Rows, x *RunStatus) error {
		var card string
		if err := r.Scan(&x.Agent, &x.State, &x.Phase, &x.Question, &x.Draft, &x.Detail, &x.Updated, &x.Name, &x.Avatar, &card); err != nil {
			return err
		}
		if x.State == "waiting_input" && (x.Phase == "options" || x.Phase == "credit_choice") {
			choices, question, ok := strings.Cut(x.Question, "\n")
			if !ok || json.Unmarshal([]byte(choices), &x.QuestionOptions) != nil {
				return ErrInput
			}
			x.Question = question
		}
		if card != "" {
			if err := json.Unmarshal([]byte(card), &x.Approval); err != nil {
				return err
			}
			if x.Approval.Automatic {
				x.State, x.Detail = "executing", "完全访问 · 正在执行"
			} else if x.Phase == "approval" {
				x.State = "waiting_approval"
			} else if x.Phase == "confirming" {
				x.State = "executing"
			}
		}
		return nil
	})
	if err == nil && len(task.Runs) == 0 {
		err = loadReportCard(ctx, tx, &task)
	}
	return task, err
}

func emitTask(ctx context.Context, tx *sql.Tx, id string) error {
	t, err := loadTask(ctx, tx, id)
	if err != nil {
		return err
	}
	if err = queueIM(ctx, tx, t); err != nil {
		return err
	}
	return emit(ctx, tx, t.Conversation, "task", t)
}

func (s *store) readSnapshot(ctx context.Context, tx *sql.Tx, c Conversation, focus string) (Snapshot, error) {
	result := Snapshot{Conversation: c, Tasks: []Task{}}
	// 私聊通知可能指向较早的任务。只在已校验归属的当前会话内优先取回它。
	rows, err := tx.QueryContext(ctx, `SELECT id FROM tasks WHERE conversation=? ORDER BY (id=?) DESC, EXISTS (
		SELECT 1 FROM runs WHERE task=tasks.id AND state IN ('queued','running','waiting_input','paused_auth','review_required')
		) DESC,created DESC LIMIT 32`, c.ID, focus)
	ids, err := collect(rows, err, func(r *sql.Rows, id *string) error { return r.Scan(id) })
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		task, err := loadTask(ctx, tx, id)
		if err != nil {
			return result, err
		}
		if err = tx.QueryRowContext(ctx, "SELECT COALESCE(max(seq),0) FROM task_steps WHERE task=?", id).Scan(&task.HistorySeq); err != nil {
			return result, err
		}
		// 按任务取原始问题和每位助理的最后回复，长任务的过程另行分页，不挤掉其他任务的结果。
		rows, err := tx.QueryContext(ctx, `SELECT pos,task,agent,text,created FROM messages WHERE task=? AND pos IN (
			SELECT min(pos) FROM messages WHERE task=? AND agent=''
			UNION ALL SELECT max(pos) FROM messages WHERE task=? AND agent<>'' GROUP BY agent
			UNION ALL SELECT pos FROM messages WHERE task=? AND agent<>'' AND text LIKE ?
		) ORDER BY pos`, id, id, id, id, ticketVisualPrefix+"%")
		messages, err := collect(rows, err, func(r *sql.Rows, m *Message) error { return r.Scan(&m.Pos, &m.TaskID, &m.Agent, &m.Text, &m.Created) })
		if err != nil {
			return result, err
		}
		result.Messages = append(result.Messages, messages...)
		result.Tasks = append(result.Tasks, task)
	}
	slices.SortFunc(result.Messages, func(a, b Message) int { return int(a.Pos - b.Pos) })
	return result, nil
}

// 快照与事件批次读取同一个数据库版本，避免重连时跳过发生在快照期间的事件。
func (s *store) read(ctx context.Context, owner int64, id string, after int64, target ...string) (snapshot *Snapshot, events []Event, err error) {
	var focus string
	if len(target) > 0 {
		focus = target[0]
	}
	if !validID(id) || after < -1 || focus != "" && !validID(focus) {
		return nil, nil, ErrInput
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		c, e := conversation(ctx, tx, owner, id)
		if e != nil {
			return e
		}
		if after < 0 || after > c.Seq || c.Seq-after > maxEvents {
			v, e := s.readSnapshot(ctx, tx, c, focus)
			snapshot = &v
			return e
		}
		rows, e := tx.QueryContext(ctx, "SELECT seq,kind,data FROM events WHERE conversation=? AND seq>? ORDER BY seq LIMIT 8", id, after)
		events, e = collect(rows, e, func(r *sql.Rows, v *Event) error {
			var data []byte
			err := r.Scan(&v.Seq, &v.Kind, &data)
			v.Data = data
			return err
		})
		if e == nil && after < c.Seq && (len(events) == 0 || events[0].Seq != after+1) {
			v, err := s.readSnapshot(ctx, tx, c, focus)
			snapshot, events = &v, nil
			return err
		}
		return e
	})
	return
}

func loadConfig(ctx context.Context, tx *sql.Tx, user int64, agent string) (ModelConfig, int64, error) {
	var cfg ModelConfig
	var raw []byte
	var rev int64
	err := tx.QueryRowContext(ctx, "SELECT config,revision FROM agent_settings WHERE owner=? AND agent=?", user, agent).Scan(&raw, &rev)
	if err != nil {
		return cfg, 0, lookup(err)
	}
	err = json.Unmarshal(raw, &cfg)
	if err == nil {
		normalizeModelConfigLimits(&cfg)
	}
	return cfg, rev, err
}

func (s *store) setConfig(ctx context.Context, owner int64, agent string, cfg ModelConfig) error {
	normalizeModelConfigLimits(&cfg)
	if !isAgent(agent) || !cfg.valid() {
		return ErrInput
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := s.admit(ctx, tx); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO agent_settings VALUES(?,?,1,?) ON CONFLICT(owner,agent)
		DO UPDATE SET revision=revision+1,config=excluded.config WHERE config<>excluded.config`, owner, agent, string(raw))
		return err
	})
}

func (s *store) sharedMemoryPath(owner int64) string {
	return filepath.Join(s.dir, "memories", strconv.FormatInt(owner, 10), "MEMORY.md")
}

func (s *store) readSharedMemory(owner int64) (string, error) {
	file, err := os.Open(s.sharedMemoryPath(owner))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 256*1024+1))
	if err != nil {
		return "", err
	}
	if !validText(string(data), 256*1024, true) {
		return "", ErrCapacity
	}
	return string(data), nil
}

func (s *store) writeSharedMemory(owner int64, content string) error {
	if !validText(content, 256*1024, true) {
		return ErrCapacity
	}
	path := s.sharedMemoryPath(owner)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if content == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	file, err := os.CreateTemp(dir, ".memory-*")
	if err != nil {
		return err
	}
	temp := file.Name()
	defer os.Remove(temp)
	if err := file.Chmod(0600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.WriteString(strings.TrimRight(content, "\n")); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(temp, path); err == nil {
		return nil
	}
	backup := path + ".previous"
	_ = os.Remove(backup)
	if err := os.Rename(path, backup); err != nil {
		return os.Rename(temp, path)
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Rename(backup, path)
		return err
	}
	return os.Remove(backup)
}

func (s *store) memory(ctx context.Context, session Session, scope string, value *string) (string, error) {
	if scope == "shared" {
		s.memoryMu.Lock()
		defer s.memoryMu.Unlock()
		if value != nil {
			content := strings.TrimSpace(*value)
			if !validText(content, 256*1024, true) {
				return "", ErrInput
			}
			if content == "" {
				if err := s.writeSharedMemory(session.UserID, ""); err != nil {
					return "", err
				}
			} else if err := s.writeSharedMemory(session.UserID, content); err != nil {
				return "", err
			}
			_, err := s.db.ExecContext(ctx, "DELETE FROM memories WHERE owner=? AND scope='shared'", session.UserID)
			return content, err
		}
		content, err := s.readSharedMemory(session.UserID)
		if err != nil || content != "" {
			return content, err
		}
		if err := s.db.QueryRowContext(ctx, "SELECT content FROM memories WHERE owner=? AND scope='shared'", session.UserID).Scan(&content); errors.Is(err, sql.ErrNoRows) {
			return "", nil
		} else if err != nil {
			return "", err
		}
		if err := s.writeSharedMemory(session.UserID, content); err != nil {
			return "", err
		}
		_, err = s.db.ExecContext(ctx, "DELETE FROM memories WHERE owner=? AND scope='shared'", session.UserID)
		return content, err
	}
	var content string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		if scope != "preferences" {
			if !validID(scope) {
				return ErrInput
			}
			if _, err := conversation(ctx, tx, session.UserID, scope); err != nil {
				return err
			}
		}
		if value != nil {
			content = strings.TrimSpace(*value)
			if !validText(content, 4096, true) {
				return ErrInput
			}
			if content == "" {
				_, err := tx.ExecContext(ctx, "DELETE FROM memories WHERE owner=? AND scope=?", session.UserID, scope)
				return err
			}
			if err := s.admit(ctx, tx); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO memories VALUES(?,?,?,?) ON CONFLICT(owner,scope)
				DO UPDATE SET content=excluded.content,updated=excluded.updated`, session.UserID, scope, content, nowMS())
			return err
		}
		err := tx.QueryRowContext(ctx, "SELECT content FROM memories WHERE owner=? AND scope=?", session.UserID, scope).Scan(&content)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	})
	return content, err
}

func (s *store) appendSharedMemory(ctx context.Context, l lease, invocation, entry string) error {
	entry = strings.TrimSpace(entry)
	if l.session.UserID < 1 || !validID(l.conversation) || !validID(l.task) || !isAgent(l.agent) ||
		!strings.HasPrefix(invocation, "call_") || !validText(entry, 1800, false) ||
		credentialMemoryPattern.MatchString(entry) {
		return ErrInput
	}
	s.memoryMu.Lock()
	defer s.memoryMu.Unlock()
	return s.tx(ctx, func(tx *sql.Tx) error {
		if err := activeLease(ctx, tx, l); err != nil {
			return err
		}
		if err := s.admit(ctx, tx); err != nil {
			return err
		}
		if _, err := conversation(ctx, tx, l.session.UserID, l.conversation); err != nil {
			return err
		}
		var belongs bool
		if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE id=? AND conversation=?)", l.task, l.conversation).Scan(&belongs); err != nil {
			return err
		}
		if !belongs {
			return ErrNotFound
		}
		current, err := s.readSharedMemory(l.session.UserID)
		if err != nil {
			return err
		}
		if current == "" {
			if err := tx.QueryRowContext(ctx, "SELECT content FROM memories WHERE owner=? AND scope='shared'", l.session.UserID).Scan(&current); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		entry = strings.ReplaceAll(entry, "\n", "\n  ")
		marker := "<!-- assistant-memory:" + invocation + " -->"
		if strings.Contains(current, marker) || strings.Contains(current, "- "+entry+"  <!-- assistant-memory:") {
			return nil
		}
		line := "- " + entry + "  " + marker
		if current = strings.TrimSpace(current); current != "" {
			current += "\n\n"
		} else {
			current = "# 助理共享记忆\n\n"
		}
		if len(current)+len(line) > 256*1024 {
			return ErrCapacity
		}
		if err := s.writeSharedMemory(l.session.UserID, current+line+"\n"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM memories WHERE owner=? AND scope='shared'", l.session.UserID)
		return err
	})
}

func (s *store) dispatch(ctx context.Context, owner Session, cid string, req Dispatch) (Task, error) {
	req.Text = strings.TrimSpace(req.Text)
	if !validID(req.RequestID) || !validID(cid) || !validText(req.Text, maxText, false) || len(req.Agents) < 1 || len(req.Agents) > 2 {
		return Task{}, ErrInput
	}
	req.Agents = slices.Clone(req.Agents)
	slices.Sort(req.Agents)
	for i, agent := range req.Agents {
		if !isAgent(agent) || i > 0 && req.Agents[i-1] == agent {
			return Task{}, ErrInput
		}
	}
	data, err := json.Marshal(req)
	if err != nil {
		return Task{}, err
	}
	hash := sha256.Sum256(data)
	var task Task
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if err := requireAssistantEnabled(ctx, tx); err != nil {
			return err
		}
		if _, err := conversation(ctx, tx, owner.UserID, cid); err != nil {
			return err
		}
		var priorID string
		var fingerprint []byte
		err := tx.QueryRowContext(ctx, "SELECT id,fingerprint FROM tasks WHERE conversation=? AND request_id=?", cid, req.RequestID).Scan(&priorID, &fingerprint)
		if err == nil {
			if !slices.Equal(fingerprint, hash[:]) {
				return ErrConflict
			}
			task, err = loadTask(ctx, tx, priorID)
			return err
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err = s.admit(ctx, tx); err != nil {
			return err
		}
		var outstanding int
		if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM runs WHERE state IN ("+liveStates+")").Scan(&outstanding); err != nil {
			return err
		}
		if outstanding+len(req.Agents) > maxQueue {
			return ErrQueue
		}
		id, now := uuid.NewString(), nowMS()
		if _, err = tx.ExecContext(ctx, "INSERT INTO tasks(id,conversation,request_id,allow_handoff,created,fingerprint) VALUES(?,?,?,?,?,?)", id, cid, req.RequestID, req.AllowHandoff, now, hash[:]); err != nil {
			return err
		}
		if owner.binding != "" {
			b, e := readBinding(ctx, tx, owner.binding)
			if e != nil || !b.live() || b.Options.Mode == "notify" || b.Options.Room != cid || !b.matches(owner) || req.AllowHandoff || len(req.Agents) != 1 {
				return ErrSession
			}
			platform := b.Platform
			if req.groupHash != "" {
				platform = feishuGroup
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO im_origins VALUES(?,?,?)", id, b.ID, platform); e != nil {
				return e
			}
			if platform == feishuGroup {
				if e = attachFeishuGroup(ctx, tx, b, id, req); e != nil {
					return e
				}
			}
		}
		for _, agent := range req.Agents {
			if err = insertRun(ctx, tx, owner, id, agent, now); err != nil {
				return err
			}
		}
		if err = addMessage(ctx, tx, cid, id, "", req.Text); err != nil {
			return err
		}
		task, err = loadTask(ctx, tx, id)
		if err != nil {
			return err
		}
		if owner.binding != "" {
			if err = queueIM(ctx, tx, task); err != nil {
				return err
			}
		}
		return emit(ctx, tx, cid, "task", task)
	})
	return task, err
}

func insertRun(ctx context.Context, tx *sql.Tx, owner Session, id, agent string, now int64) error {
	var paused bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM controls WHERE paused=1 AND agent IN ('all',?))", agent).Scan(&paused); err != nil {
		return err
	}
	if paused {
		return ErrPaused
	}
	cfg, rev, err := loadConfig(ctx, tx, owner.UserID, agent)
	if errors.Is(err, ErrNotFound) {
		return ErrModel
	}
	if err != nil {
		return err
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO runs(task,agent,state,updated,enqueued,session_id,token_version,session_exp,revision,config)
		VALUES(?,?,'queued',?,?,?,?,?,?,?)`, id, agent, now, now, owner.ID, owner.Version, owner.ExpiresAt.UnixMilli(), rev, string(raw))
	return err
}

func (s *store) admit(ctx context.Context, tx *sql.Tx) error {
	// 给在途任务、取消记录和回滚日志留足空间，避免排队把数据库写满。
	var pages, free, max int64
	for name, value := range map[string]*int64{"page_count": &pages, "freelist_count": &free, "max_page_count": &max} {
		if err := tx.QueryRowContext(ctx, "PRAGMA "+name).Scan(value); err != nil {
			return err
		}
	}
	if max-pages+free < 8192 || !hasDiskReserve(s.dir, 160<<20) {
		return ErrCapacity
	}
	return nil
}

func (s *store) cleanup(ctx context.Context, retention time.Duration) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		cutoff := time.Now().Add(-retention)
		if _, err := tx.ExecContext(ctx, "DELETE FROM ticket_jobs WHERE updated<?", cutoff.UnixMilli()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM conversations WHERE id IN (SELECT id FROM conversations WHERE updated<? AND NOT EXISTS(
			SELECT 1 FROM tasks JOIN runs ON runs.task=tasks.id WHERE tasks.conversation=conversations.id
			AND runs.state IN ('running','queued','waiting_input','paused_auth','review_required')) LIMIT 16)`, cutoff.UnixMilli()); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "DELETE FROM token_budgets WHERE day<?", time.Now().AddDate(0, -2, 0).Format("2006-01-02"))
		return err
	})
}

func (s *store) status(ctx context.Context) (int, int, map[string]bool, error) {
	var running, waiting int
	err := s.db.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE state='running')+(SELECT count(*) FROM report_cards WHERE state='running')+(SELECT count(*) FROM ticket_jobs WHERE state IN ('working','sending')),
		count(*) FILTER(WHERE state IN ('queued','waiting_input','paused_auth'))+(SELECT count(*) FROM ticket_jobs WHERE state='queued') FROM runs INDEXED BY runs_open
		WHERE state IN ('queued','running','waiting_input','paused_auth')`).Scan(&running, &waiting)
	if err != nil {
		return 0, 0, nil, err
	}
	rows, err := s.db.QueryContext(ctx, "SELECT agent,paused FROM controls")
	if err != nil {
		return 0, 0, nil, err
	}
	defer rows.Close()
	paused := map[string]bool{}
	for rows.Next() {
		var agent string
		var state bool
		if err := rows.Scan(&agent, &state); err != nil {
			return 0, 0, nil, err
		}
		paused[agent] = state
	}
	return running, waiting, paused, rows.Err()
}
