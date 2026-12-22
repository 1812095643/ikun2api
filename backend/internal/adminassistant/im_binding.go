package adminassistant

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/MACOS-DO/sub4api/internal/monitoring/domain"
	"github.com/google/uuid"
)

type imOptions struct {
	Channel string `json:"channel"`
	Room    string `json:"room"`
	Mode    string `json:"mode"`
	Agent   string `json:"agent"`
	Minutes int    `json:"minutes"`
	Amounts bool   `json:"amounts"`
	Web     bool   `json:"web"`
}
type imBinding struct {
	ID                      string    `json:"id"`
	Owner                   int64     `json:"-"`
	Platform                string    `json:"platform"`
	Stamp                   string    `json:"-"`
	Options                 imOptions `json:"options"`
	Expires                 int64     `json:"expires"`
	Deadline                int64     `json:"deadline"`
	Active                  bool      `json:"active"`
	Delivery                string    `json:"delivery"`
	LastTask                string    `json:"last_task"`
	sessionID, sender, chat string
	version                 int64
}
type imChannel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	Ready    bool   `json:"ready"`
	Cards    bool   `json:"cards"`
	Amounts  bool   `json:"amounts"`
	Received int64  `json:"received"`
	Count    int    `json:"count"`
}
type imPair struct {
	ID        string `json:"id"`
	Challenge string `json:"challenge"`
	Deadline  int64  `json:"deadline"`
}

func imStamp(c domain.Channel) string {
	return fmt.Sprintf("%d:%d", c.Revision, c.UpdatedAt.UnixMicro())
}
func imHash(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func (b imBinding) session() Session {
	return Session{UserID: b.Owner, ID: b.sessionID, Version: b.version, ExpiresAt: time.UnixMilli(b.Expires), binding: b.ID}
}
func (b imBinding) live() bool {
	return b.Active && b.Expires > nowMS() && b.sender != "" && b.chat != ""
}
func (b imBinding) matches(s Session) bool {
	return s.binding == b.ID && s.UserID == b.Owner && b.sessionID == s.ID && b.version == s.Version && s.ExpiresAt.UnixMilli() == b.Expires
}

type imReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readBinding(ctx context.Context, db imReader, id string) (b imBinding, err error) {
	var options string
	err = db.QueryRowContext(ctx, `SELECT id,owner,stamp,platform,options,session_id,token_version,expires,deadline,active,sender,chat FROM im_bindings WHERE id=?`, id).
		Scan(&b.ID, &b.Owner, &b.Stamp, &b.Platform, &options, &b.sessionID, &b.version, &b.Expires, &b.Deadline, &b.Active, &b.sender, &b.chat)
	if err != nil {
		return b, lookup(err)
	}
	err = json.Unmarshal([]byte(options), &b.Options)
	return
}

func (r *Runtime) imStep(ctx context.Context, s Session) error {
	if r.totp == nil || r.users == nil {
		return ErrUnavailable
	}
	u, err := r.users.GetByID(ctx, s.UserID)
	if err != nil || !u.TotpEnabled {
		return errNoTotp
	}
	ok, err := r.totp.HasStepUpGrant(ctx, s.UserID, s.ID)
	if err != nil || !ok {
		return errStepUp
	}
	return nil
}

// 渠道版本与更新时间同时锁定，删除后用相同编号重建也不能复活旧绑定。
func (r *Runtime) imCurrent(ctx context.Context, b imBinding) bool {
	if !r.CanRun() || b.Expires <= nowMS() || r.db == nil {
		return false
	}
	var rev int
	var updated time.Time
	e := r.db.QueryRowContext(ctx, `SELECT revision,updated_at FROM ops_monitor_channels WHERE id=$1 AND kind=$2 AND enabled AND settings->>'assistant_im'='true'`, b.Options.Channel, b.Platform).Scan(&rev, &updated)
	return e == nil && imStamp(domain.Channel{Revision: rev, UpdatedAt: updated}) == b.Stamp
}
func (r *Runtime) checkIM(ctx context.Context, s Session) error {
	if s.binding == "" {
		return nil
	}
	b, e := readBinding(ctx, r.store.db, s.binding)
	if e != nil || !b.live() || !b.matches(s) || b.Options.Mode == "notify" || !r.imCurrent(ctx, b) {
		return ErrSession
	}
	return nil
}

func (r *Runtime) imList(ctx context.Context, owner int64) (any, error) {
	channels := []imChannel{}
	if r.reports != nil {
		items, e := r.reports.Store.Channels(ctx)
		if e != nil {
			return nil, e
		}
		for _, c := range items {
			if !c.AssistantIM() {
				continue
			}
			ch := imChannel{ID: c.ID, Platform: c.Kind, Name: c.Name, Amounts: c.Settings["im_amounts"] == "true", Cards: c.Settings["im_cards"] == "true"}
			if p := r.imPeer(c.ID); p != nil && imStamp(p.client.Channel) == imStamp(c) {
				ch.Ready = r.CanRun() && p.client.Ready()
				ch.Received = p.client.Received()
			}
			if e = r.store.db.QueryRowContext(ctx, "SELECT count(*) FROM im_bindings WHERE channel=? AND active=1 AND expires>?", c.ID, nowMS()).Scan(&ch.Count); e != nil {
				return nil, e
			}
			channels = append(channels, ch)
		}
	}
	rows, err := r.store.db.QueryContext(ctx, `SELECT id,options,platform,active,expires,deadline,
 COALESCE((SELECT state FROM im_outbox WHERE binding=b.id ORDER BY updated DESC LIMIT 1),''),
 COALESCE((SELECT task FROM im_outbox WHERE binding=b.id ORDER BY updated DESC LIMIT 1),'')
 FROM im_bindings b WHERE owner=? AND expires>? AND (active OR deadline>?) ORDER BY created DESC`, owner, nowMS(), nowMS())
	bindings, e := collect(rows, err, func(row *sql.Rows, b *imBinding) error {
		var opts string
		if e := row.Scan(&b.ID, &opts, &b.Platform, &b.Active, &b.Expires, &b.Deadline, &b.Delivery, &b.LastTask); e != nil {
			return e
		}
		return json.Unmarshal([]byte(opts), &b.Options)
	})
	if e != nil {
		return nil, e
	}
	return map[string]any{"channels": channels, "bindings": bindings}, nil
}

func (r *Runtime) imBegin(ctx context.Context, s Session, o imOptions) (imPair, error) {
	p := r.imPeer(o.Channel)
	if p == nil || !p.client.Ready() {
		return imPair{}, ErrUnavailable
	}
	r.decisions.Lock()
	defer r.decisions.Unlock()
	r.imGate.Lock()
	defer r.imGate.Unlock()
	return r.beginBinding(ctx, s, o, p.client.Channel)
}
func (r *Runtime) beginBinding(ctx context.Context, s Session, o imOptions, c domain.Channel) (imPair, error) {
	if !isAgent(o.Agent) || !validID(o.Room) || o.Minutes < 5 || o.Minutes > 480 || !c.AssistantIM() || c.ID != o.Channel ||
		(o.Mode != "notify" && o.Mode != "request" && o.Mode != "approve") || (o.Mode == "approve" && c.Settings["im_cards"] != "true") ||
		(o.Amounts && c.Settings["im_amounts"] != "true") {
		return imPair{}, ErrInput
	}
	if o.Mode == "notify" {
		o.Web = true
	}
	expiry := minTime(time.Now().Add(time.Duration(o.Minutes)*time.Minute), s.ExpiresAt).UnixMilli()
	pair := imPair{uuid.NewString(), strings.ReplaceAll(uuid.NewString(), "-", ""), min(expiry, nowMS()+300000)}
	if !r.imCurrent(ctx, imBinding{Platform: c.Kind, Stamp: imStamp(c), Options: o, Expires: expiry}) {
		return imPair{}, ErrSession
	}
	rows, err := r.store.db.QueryContext(ctx, "SELECT id FROM im_bindings WHERE owner=? AND channel=?", s.UserID, o.Channel)
	ids, err := collect(rows, err, func(row *sql.Rows, id *string) error { return row.Scan(id) })
	if err != nil {
		return imPair{}, ErrUnavailable
	}
	for _, id := range ids {
		if err = r.revokeIMLocked(ctx, s.UserID, id); err != nil {
			return imPair{}, err
		}
	}
	raw, _ := json.Marshal(o)
	err = r.store.tx(ctx, func(tx *sql.Tx) error {
		if _, e := conversation(ctx, tx, s.UserID, o.Room); e != nil {
			return e
		}
		if e := r.store.admit(ctx, tx); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, "DELETE FROM im_bindings WHERE owner=? AND channel=? AND active=0", s.UserID, o.Channel); e != nil {
			return e
		}
		res, e := tx.ExecContext(ctx, `INSERT OR IGNORE INTO im_bindings(id,owner,channel,stamp,platform,room,options,session_id,token_version,expires,challenge,deadline,created)
  SELECT ?,?,?,?,?,?,?,?,?,?,?,?,? WHERE (SELECT count(*) FROM im_bindings)<64 AND (SELECT enabled FROM assistant_switch)`, pair.ID, s.UserID, c.ID, imStamp(c), c.Kind, o.Room, string(raw), s.ID, s.Version, expiry, imHash(pair.Challenge), pair.Deadline, nowMS())
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrConflict
		}
		return nil
	})
	return pair, err
}

func (r *Runtime) imConfirm(ctx context.Context, s Session, id, proof string) error {
	if e := r.imStep(ctx, s); e != nil {
		return e
	}
	r.decisions.Lock()
	defer r.decisions.Unlock()
	r.imGate.Lock()
	defer r.imGate.Unlock()
	if !validID(id) || len(proof) != 8 {
		return ErrInput
	}
	b, e := readBinding(ctx, r.store.db, id)
	if e != nil || b.Owner != s.UserID || s.ID != b.sessionID || b.version != s.Version || !r.imCurrent(ctx, b) {
		return ErrSession
	}
	passed := false
	err := r.store.tx(ctx, func(tx *sql.Tx) error {
		var digest string
		if e := tx.QueryRowContext(ctx, `SELECT proof FROM im_bindings WHERE id=? AND owner=? AND active=0 AND deadline>? AND sender<>'' AND attempts<5 AND proof<>''`, id, s.UserID, nowMS()).Scan(&digest); e != nil {
			return ErrConflict
		}
		if subtle.ConstantTimeCompare([]byte(digest), []byte(imHash(strings.ToUpper(proof)))) != 1 {
			_, e := tx.ExecContext(ctx, "UPDATE im_bindings SET attempts=attempts+1 WHERE id=?", id)
			return e
		}
		passed = true
		_, e := tx.ExecContext(ctx, "UPDATE im_bindings SET active=1,proof='',created=? WHERE id=?", nowMS(), id)
		return e
	})
	if err == nil && !passed {
		return ErrInput
	}
	return err
}
func (r *Runtime) revokeIM(ctx context.Context, owner int64, id string) error {
	if !validID(id) {
		return ErrInput
	}
	r.decisions.Lock()
	defer r.decisions.Unlock()
	r.imGate.Lock()
	defer r.imGate.Unlock()
	return r.revokeIMLocked(ctx, owner, id)
}

func (r *Runtime) revokeIMLocked(ctx context.Context, owner int64, id string) error {
	var tasks []string
	err := r.store.tx(ctx, func(tx *sql.Tx) error {
		b, e := readBinding(ctx, tx, id)
		if e != nil || b.Owner != owner {
			return ErrNotFound
		}
		if _, e := tx.ExecContext(ctx, "DELETE FROM im_bindings WHERE id=?", id); e != nil {
			return e
		}
		rows, e := tx.QueryContext(ctx, "SELECT DISTINCT task FROM runs WHERE task IN(SELECT task FROM im_origins WHERE binding=?) AND (state IN ("+liveStates+") OR phase='confirming')", id)
		tasks, e = collect(rows, e, func(row *sql.Rows, x *string) error { return row.Scan(x) })
		if e != nil {
			return e
		}
		return stopWhere(ctx, tx, "task IN (SELECT task FROM im_origins WHERE binding=?)", id)
	})
	if err == nil {
		for _, task := range tasks {
			r.interrupt(task, "")
			r.cancelReview(task, "")
		}
	}
	return err
}

func (r *Runtime) expireIM(ctx context.Context) {
	rows, e := r.store.db.QueryContext(ctx, "SELECT id FROM im_bindings")
	ids, e := collect(rows, e, func(row *sql.Rows, x *string) error { return row.Scan(x) })
	if e != nil {
		return
	}
	for _, id := range ids {
		b, e := readBinding(ctx, r.store.db, id)
		if e != nil {
			continue
		}
		if (!b.Active && b.Deadline <= nowMS()) || !r.imCurrent(ctx, b) || b.session().check(ctx, r.auth) != nil {
			if ctx.Err() != nil {
				return
			}
			_ = r.revokeIM(ctx, b.Owner, b.ID)
		}
	}
	_, _ = r.store.db.ExecContext(ctx, "DELETE FROM im_inbox WHERE received<?", nowMS()-24*3600000)
	_, _ = r.store.db.ExecContext(ctx, "DELETE FROM im_outbox WHERE updated<? AND state NOT IN ('pending','sending')", nowMS()-24*3600000)
}

var errIMSkip = errors.New("已忽略不属于当前私聊的事件")
