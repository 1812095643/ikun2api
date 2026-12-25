package adminassistant

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/httputil"
)

type Status struct {
	Ready         bool              `json:"ready"`
	States        map[string]string `json:"states,omitempty"`
	Enabled       bool              `json:"enabled"`
	Slots         int               `json:"slots"`
	MaxSlots      int               `json:"max_slots"`
	RetentionDays int               `json:"retention_days"`
	Builtin       bool              `json:"builtin"`
	Running       int               `json:"running"`
	Waiting       int               `json:"waiting"`
	Paused        map[string]bool   `json:"paused,omitempty"`
}

// Serve 只能由受管管理员会话路由调用。参数仅来自已验证的会话，不从 JSON 解释用户身份。
func (r *Runtime) Serve(w http.ResponseWriter, req *http.Request, session Session, action, id, agent string) {
	if !r.Enabled() {
		if action == "status" {
			writeJSON(w, Status{})
			return
		}
		writeError(w, ErrUnavailable)
		return
	}
	if r.disabled.Load() {
		switch action {
		case "im_list", "im_revoke", "status", "toggle", "limits", "get_config", "set_config", "avatar", "upload", "choices", "models", "list", "create", "rename", "delete", "snapshot", "steps", "receipts", "get_memory", "set_memory":
		default:
			writeError(w, ErrUnavailable)
			return
		}
	}
	if action == "events" {
		r.serveEvents(w, req, session, id)
		return
	}
	select {
	case r.requests <- struct{}{}:
		defer func() { <-r.requests }()
	default:
		writeError(w, ErrBusy)
		return
	}
	timeout := 5 * time.Second
	if action == "decision" || action == "im_revoke" {
		timeout = 29 * time.Second
	} else if action == "models" || action == "choices" {
		timeout = 20 * time.Second
	}
	ctx, cancel := context.WithTimeout(req.Context(), timeout)
	defer cancel()
	if err := session.check(ctx, r.auth); err != nil {
		writeError(w, err)
		return
	}
	var result any
	var err error
	switch action {
	case "im_list":
		result, err = r.imList(ctx, session.UserID)
	case "im_begin":
		var opts imOptions
		if err = readInput(ctx, w, req, &opts); err == nil {
			result, err = r.imBegin(ctx, session, opts)
		}
	case "im_confirm":
		var input struct {
			Proof string `json:"proof"`
		}
		if err = readInput(ctx, w, req, &input); err == nil {
			err = r.imConfirm(ctx, session, id, input.Proof)
		}
	case "im_revoke":
		err = r.revokeIM(ctx, session.UserID, id)
	case "status":
		var s Status
		limits := r.currentLimits()
		s.Ready, s.Enabled, s.Builtin = true, !r.disabled.Load(), r.builtin
		s.Slots, s.MaxSlots, s.RetentionDays = limits.Slots, r.slots, limits.RetentionDays
		s.Running, s.Waiting, s.Paused, err = r.store.status(ctx)
		s.States = map[string]string{}
		for _, id := range agents {
			var state string
			if r.store.db.QueryRowContext(ctx, `SELECT state FROM (
				SELECT state,updated FROM runs WHERE agent=? AND state IN ('running','waiting_input','queued','paused_auth')
				UNION ALL SELECT CASE WHEN state='queued' THEN 'queued' ELSE 'ticket' END,updated FROM ticket_jobs WHERE agent=? AND state IN ('working','queued','sending')
			 UNION ALL SELECT 'report',updated FROM report_cards WHERE agent=? AND state='running'
    ) ORDER BY state IN ('running','ticket','report') DESC, updated DESC LIMIT 1`, id, id, id).Scan(&state) == nil {
				s.States[id] = state
			}
		}
		result = s
	case "limits":
		var in RuntimeLimits
		if err = readInput(ctx, w, req, &in); err == nil {
			err = r.setLimits(ctx, in)
		}
	case "toggle":
		var in struct {
			Enabled *bool `json:"enabled"`
		}
		if err = readInput(ctx, w, req, &in); err == nil {
			if in.Enabled == nil {
				err = ErrInput
				break
			}
			err = r.toggle(ctx, *in.Enabled)
		}
	case "choices":
		page, _ := strconv.Atoi(req.URL.Query().Get("page"))
		result, err = r.choices(ctx, session.UserID, page)
	case "models":
		keyID, parseErr := strconv.ParseInt(id, 10, 64)
		if parseErr != nil {
			err = ErrInput
		} else {
			result, err = r.modelsForKey(ctx, session.UserID, keyID)
		}
	case "avatar":
		if err = r.avatar(ctx, w, session.UserID, id); err == nil {
			return
		}
	case "upload":
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(5 * time.Second))
		data, e := io.ReadAll(http.MaxBytesReader(w, req.Body, 128<<10))
		_ = rc.SetReadDeadline(time.Time{})
		if e != nil {
			err = ErrLarge
		} else {
			result, err = r.store.upload(ctx, session.UserID, bytes.NewReader(data))
		}
	case "decision":
		var d decision
		if err = readInput(ctx, w, req, &d); err == nil {
			err = r.decide(ctx, session, id, agent, d)
		}
	case "list":
		result, err = r.store.conversations(ctx, session.UserID)
	case "create":
		var input struct {
			Title string `json:"title"`
		}
		if err = readInput(ctx, w, req, &input); err == nil {
			result, err = r.store.create(ctx, session.UserID, input.Title)
		}
	case "rename":
		var input struct {
			Title string `json:"title"`
		}
		if err = readInput(ctx, w, req, &input); err == nil {
			err = r.store.renameConversation(ctx, session.UserID, id, input.Title)
		}
	case "delete":
		err = r.store.deleteConversation(ctx, session.UserID, id)
	case "snapshot":
		result, _, err = r.store.read(ctx, session.UserID, id, -1, req.URL.Query().Get("task"))
	case "steps":
		before, e := strconv.ParseInt(req.URL.Query().Get("before"), 10, 64)
		if e != nil {
			err = ErrInput
			break
		}
		result, err = r.store.steps(ctx, session.UserID, id, before)
	case "receipts":
		offset := 0
		if value := req.URL.Query().Get("offset"); value != "" {
			offset, err = strconv.Atoi(value)
			if err != nil {
				err = ErrInput
				break
			}
		}
		result, err = r.store.receipts(ctx, session.UserID, id, offset)
	case "dispatch":
		var input Dispatch
		if err = readInput(ctx, w, req, &input); err == nil {
			result, err = r.store.dispatch(ctx, session, id, input)
		}
	case "support_draft", "support_current", "support_send", "support_discard":
		ticketID, e := strconv.ParseInt(id, 10, 64)
		if e != nil || ticketID < 1 {
			err = ErrInput
			break
		}
		var input struct {
			Source  int64  `json:"source_message_id"`
			Content string `json:"content"`
			AsAdmin bool   `json:"as_admin"`
		}
		if action == "support_current" {
			input.Source, _ = strconv.ParseInt(req.URL.Query().Get("source_message_id"), 10, 64)
		} else if err = readInput(ctx, w, req, &input); err != nil {
			break
		}
		if input.Source < 1 {
			err = ErrInput
			break
		}
		switch action {
		case "support_draft":
			err = r.QueueTicket(ctx, ticketID, input.Source, false)
			if err != nil {
				break
			}
			fallthrough
		case "support_current":
			result, err = r.ticketStatus(ctx, ticketID, input.Source)
		case "support_send":
			err = r.sendTicket(ctx, ticketID, input.Source, agent, &session, input.Content, input.AsAdmin)
		case "support_discard":
			if !r.decisions.TryLock() {
				err = ErrBusy
				break
			}
			var res sql.Result
			res, err = r.store.db.ExecContext(ctx, "DELETE FROM ticket_jobs WHERE ticket=? AND source=? AND id=? AND state='draft'", ticketID, input.Source, agent)
			r.decisions.Unlock()
			if err == nil {
				if n, _ := res.RowsAffected(); n != 1 {
					err = ErrConflict
				}
			}
		}
	case "resume":
		var input struct {
			Text     string `json:"text"`
			Expected int64  `json:"updated_at_ms"`
		}
		if err = readInput(ctx, w, req, &input); err == nil {
			err = r.store.resume(ctx, session, id, agent, input.Text, input.Expected)
		}
	case "stop":
		err = r.store.stop(ctx, session.UserID, id, agent)
		if err == nil {
			r.interrupt(id, agent)
			r.cancelReview(id, agent)
		}
	case "control":
		var input struct {
			Paused *bool `json:"paused"`
		}
		if err = readInput(ctx, w, req, &input); err == nil {
			if input.Paused == nil {
				err = ErrInput
				break
			}
			r.decisions.Lock()
			err = r.store.control(ctx, agent, *input.Paused)
			r.decisions.Unlock()
			if err == nil && *input.Paused {
				r.interrupt("", agent)
				r.cancelReview("", agent)
			}
		}
	case "get_config":
		if !isAgent(agent) {
			err = ErrInput
			break
		}
		err = r.store.tx(ctx, func(tx *sql.Tx) error {
			var cfg ModelConfig
			cfg, _, err = loadConfig(ctx, tx, session.UserID, agent)
			if errors.Is(err, ErrNotFound) {
				err = nil
			}
			result = cfg
			return err
		})
	case "set_config":
		var cfg ModelConfig
		if !isAgent(agent) {
			err = ErrInput
			break
		}
		if err = readInput(ctx, w, req, &cfg); err != nil {
			break
		}
		cfg = r.applyModelDefaults(cfg)
		if cfg.Avatar != "" {
			var found bool
			if r.store.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM avatars WHERE id=? AND owner=?)", cfg.Avatar, session.UserID).Scan(&found) != nil || !found {
				err = ErrInput
				break
			}
		}
		if _, err = r.key(ctx, session.UserID, cfg); err == nil {
			r.decisions.Lock()
			err = r.store.setConfig(ctx, session.UserID, agent, cfg)
			r.decisions.Unlock()
		}
	case "get_memory", "set_memory":
		scope := id
		var value *string
		if action == "set_memory" {
			var input struct {
				Content *string `json:"content"`
			}
			if err = readInput(ctx, w, req, &input); err != nil {
				break
			}
			if input.Content == nil {
				err = ErrInput
				break
			}
			value = input.Content
		}
		var content string
		content, err = r.store.memory(ctx, session, scope, value)
		result = map[string]string{"content": content}
	default:
		err = ErrNotFound
	}
	if err != nil {
		writeError(w, err)
		return
	}
	if result == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, result)
}

func (r *Runtime) interrupt(task, agent string) {
	for _, w := range r.workers {
		w.interrupt(task, agent)
	}
}

func readInput(ctx context.Context, w http.ResponseWriter, req *http.Request, target any) error {
	if req.ContentLength > maxBody {
		return ErrLarge
	}
	if req.Body == nil {
		return ErrInput
	}
	rc := http.NewResponseController(w)
	_ = rc.SetReadDeadline(time.Now().Add(5 * time.Second))
	defer rc.SetReadDeadline(time.Time{})
	ctx, release := workerBudget(ctx)
	defer release()
	if httputil.ReserveRequestBodyMemory(ctx, 4*maxBody) != nil {
		return ErrBusy
	}
	reader := http.MaxBytesReader(w, req.Body, maxBody)
	raw, err := io.ReadAll(reader)
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			return ErrLarge
		}
		return ErrInput
	}
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return ErrInput
	}
	return decodeStrict(raw, target)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	if err == errStepUp || err == errNoTotp {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		writeJSON(w, map[string]string{"reason": map[bool]string{true: "STEP_UP_REQUIRED", false: "STEP_UP_TOTP_NOT_ENABLED"}[err == errStepUp], "message": err.Error()})
		return
	}
	e := publicError(err)
	status := http.StatusServiceUnavailable
	switch e {
	case ErrSession:
		status = http.StatusUnauthorized
	case ErrInput:
		status = http.StatusBadRequest
	case ErrLarge:
		status = http.StatusRequestEntityTooLarge
	case ErrNotFound:
		status = http.StatusNotFound
	case ErrConflict, ErrPaused, ErrModel, ErrNoKnowledge:
		status = http.StatusConflict
	case ErrBudget, ErrQueue:
		status = http.StatusTooManyRequests
	}
	if status == http.StatusServiceUnavailable {
		w.Header().Set("Retry-After", "2")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": e.Error()})
}

func (r *Runtime) serveEvents(w http.ResponseWriter, req *http.Request, session Session, id string) {
	select {
	case r.streams <- struct{}{}:
		defer func() { <-r.streams }()
	default:
		writeError(w, ErrBusy)
		return
	}
	cursor := req.Header.Get("Last-Event-ID")
	if cursor == "" {
		cursor = req.URL.Query().Get("after")
	}
	after := int64(-1)
	if cursor != "" {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || n < 0 {
			writeError(w, ErrInput)
			return
		}
		after = n
	}
	rc := http.NewResponseController(w)
	// 无法强制每次写入超时时，不占住有界的监听槽位。
	if err := rc.SetWriteDeadline(time.Now().Add(4 * time.Second)); err != nil {
		writeError(w, ErrUnavailable)
		return
	}
	_ = rc.SetWriteDeadline(time.Time{})
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()
	stop := context.AfterFunc(r.ctx, cancel)
	defer stop()
	poll := time.NewTicker(400 * time.Millisecond)
	defer poll.Stop()
	focus := req.URL.Query().Get("task")
	first := true
	nextAuth := time.Time{}
	nextPing := time.Time{}
	for {
		if r.disabled.Load() {
			return
		}
		callCtx, release := context.WithTimeout(ctx, 2*time.Second)
		if time.Now().After(nextAuth) {
			if err := session.check(callCtx, r.auth); err != nil {
				release()
				if first {
					writeError(w, err)
				}
				return
			}
			nextAuth = time.Now().Add(time.Second)
		}
		snapshot, events, err := r.store.read(callCtx, session.UserID, id, after, focus)
		release()
		if !session.ExpiresAt.After(time.Now()) {
			if first {
				writeError(w, ErrSession)
			}
			return
		}
		if err != nil {
			if first {
				writeError(w, err)
			}
			return
		}
		if first {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("X-Accel-Buffering", "no")
			first = false
		}
		if snapshot != nil {
			body, e := json.Marshal(snapshot)
			if e != nil || sendEvent(w, rc, snapshot.Conversation.Seq, "snapshot", body) != nil {
				return
			}
			after = snapshot.Conversation.Seq
			nextPing = time.Now().Add(12 * time.Second)
		}
		for _, event := range events {
			if !session.ExpiresAt.After(time.Now()) || sendEvent(w, rc, event.Seq, event.Kind, event.Data) != nil {
				return
			}
			after = event.Seq
			nextPing = time.Now().Add(12 * time.Second)
		}
		if time.Now().After(nextPing) {
			if streamWrite(w, rc, []byte(": keepalive\n\n")) != nil {
				return
			}
			nextPing = time.Now().Add(12 * time.Second)
		}
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		}
	}
}

func sendEvent(w http.ResponseWriter, rc *http.ResponseController, id int64, kind string, raw []byte) error {
	header := "id: " + strconv.FormatInt(id, 10) + "\nevent: " + kind + "\ndata: "
	line := make([]byte, 0, len(header)+len(raw)+2)
	line = append(line, header...)
	line = append(line, raw...)
	line = append(line, '\n', '\n')
	return streamWrite(w, rc, line)
}

func streamWrite(w http.ResponseWriter, rc *http.ResponseController, body []byte) error {
	if err := rc.SetWriteDeadline(time.Now().Add(4 * time.Second)); err != nil {
		return err
	}
	defer rc.SetWriteDeadline(time.Time{})
	if _, err := w.Write(body); err != nil {
		return err
	}
	return rc.Flush()
}
