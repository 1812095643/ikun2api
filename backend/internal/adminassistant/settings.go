package adminassistant

import (
	"bytes"
	"context"
	"database/sql"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"

	"github.com/MACOS-DO/sub4api/internal/pkg/pagination"
	"github.com/MACOS-DO/sub4api/internal/service"
	"github.com/google/uuid"
)

type modelChoice struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	GroupID int64  `json:"group_id"`
	Group   string `json:"group"`
}

type modelOption struct {
	Name            string `json:"name"`
	ContextWindow   int64  `json:"context_window,omitempty"`
	MaxOutputTokens int64  `json:"max_output_tokens,omitempty"`
}

type RuntimeLimits struct {
	Slots         int `json:"slots"`
	RetentionDays int `json:"retention_days"`
}

func (l RuntimeLimits) valid(capacity int) bool {
	return l.Slots >= 1 && l.Slots <= min(2, capacity) && l.RetentionDays >= 1 && l.RetentionDays <= 90
}

func (r *Runtime) currentLimits() RuntimeLimits {
	if l := r.limits.Load(); l != nil {
		return *l
	}
	return RuntimeLimits{Slots: r.slots, RetentionDays: 90}
}

func (r *Runtime) setLimits(ctx context.Context, next RuntimeLimits) error {
	if !next.valid(r.slots) {
		return ErrInput
	}
	r.decisions.Lock()
	defer r.decisions.Unlock()
	// 单槽共用与双槽独立切换时，不让同一位助理在两个槽同时领到任务。
	if next.Slots != r.currentLimits().Slots {
		if !r.workGate.TryLock() {
			return ErrBusy
		}
		defer r.workGate.Unlock()
	}
	_, err := r.store.db.ExecContext(ctx, "INSERT OR REPLACE INTO runtime_limits(singleton,slots,retention_days) VALUES(1,?,?)", next.Slots, next.RetentionDays)
	if err == nil {
		r.limits.Store(&next)
	}
	return err
}

func (r *Runtime) choices(ctx context.Context, user int64, page int) (any, error) {
	s, ok := r.models.(*service.APIKeyService)
	if !ok || page < 1 || page > 1000 {
		return nil, ErrInput
	}
	keys, p, e := s.List(ctx, user, pagination.PaginationParams{Page: page, PageSize: 100}, service.APIKeyListFilters{Status: service.StatusAPIKeyActive})
	if e != nil {
		return nil, e
	}
	list := []modelChoice{}
	for _, k := range keys {
		if k.UserID != user || k.TeamID != 0 || k.GroupID == nil || k.Group == nil || k.Group.Status != service.StatusActive || !k.IsActive() || k.IsExpired() || k.IsQuotaExhausted() || len(k.RouteGroupIDs) > 0 {
			continue
		}
		list = append(list, modelChoice{k.ID, k.Name, *k.GroupID, k.Group.Name})
	}
	return map[string]any{"items": list, "more": p != nil && p.Total > int64(page*100)}, nil
}

func (r *Runtime) modelsForKey(ctx context.Context, user, keyID int64) ([]modelOption, error) {
	if keyID < 1 || r.catalog == nil {
		return nil, ErrInput
	}
	key, err := r.models.GetByID(ctx, keyID)
	if err != nil || key == nil || key.UserID != user || key.TeamID != 0 || key.GroupID == nil ||
		key.Group == nil || key.Group.ID != *key.GroupID || key.Group.Status != service.StatusActive ||
		!key.IsActive() || key.IsExpired() || key.IsQuotaExhausted() || len(key.RouteGroupIDs) > 0 {
		return nil, ErrModel
	}
	names := r.catalog.GetAvailableModels(ctx, key.GroupID, key.Group.Platform)
	if key.Group.ModelAllowlistEnabled() {
		names = key.Group.ModelAllowlist.FilterForListing(names)
	}
	if len(names) > 2048 {
		names = names[:2048]
	}
	models := make([]modelOption, 0, len(names))
	for _, name := range names {
		item := modelOption{Name: name}
		if price := r.pricing.GetIdentifiedModelPricing(name); price != nil {
			item.ContextWindow = price.ContextWindow
			item.MaxOutputTokens = price.MaxOutputTokens
		}
		models = append(models, item)
	}
	return models, nil
}

// 只接收小尺寸本地图片，解码后重编码，丢弃原文件名、附加数据和元信息。
func (s *store) upload(ctx context.Context, user int64, reader io.Reader) (any, error) {
	data, e := io.ReadAll(io.LimitReader(reader, 128*1024+1))
	if e != nil || len(data) > 128*1024 {
		return nil, ErrLarge
	}
	info, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || info.Width <= 0 || info.Height <= 0 || info.Width > 256 || info.Height > 256 {
		return nil, ErrInput
	}
	pic, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return nil, ErrInput
	}
	var buf bytes.Buffer
	if png.Encode(&buf, pic) != nil || buf.Len() > 256*1024 {
		return nil, ErrLarge
	}
	id := uuid.NewString()
	e = s.tx(ctx, func(tx *sql.Tx) error {
		if e := s.admit(ctx, tx); e != nil {
			return e
		}
		var count int
		if e := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM avatars WHERE owner=?", user).Scan(&count); e != nil {
			return e
		}
		if count >= 64 {
			return ErrCapacity
		}
		_, e := tx.ExecContext(ctx, "INSERT INTO avatars VALUES(?,?,?,?)", id, user, buf.Bytes(), nowMS())
		return e
	})
	return map[string]string{"id": id}, e
}

// 入口鉴权与入队之间可能有另一设备停用助理。和停用共用写事务边界，防止重新开启后执行旧请求。
func requireAssistantEnabled(ctx context.Context, tx *sql.Tx) error {
	var enabled bool
	if err := tx.QueryRowContext(ctx, "SELECT enabled FROM assistant_switch WHERE singleton=1").Scan(&enabled); err != nil || !enabled {
		return ErrUnavailable
	}
	return nil
}

func (r *Runtime) toggle(ctx context.Context, on bool) error {
	r.decisions.Lock()
	defer r.decisions.Unlock()
	e := r.store.tx(ctx, func(tx *sql.Tx) error {
		if on {
			if err := r.store.admit(ctx, tx); err != nil {
				return err
			}
		}
		if err := reportCutoff(ctx, tx, "all"); err != nil {
			return err
		}
		if _, e := tx.ExecContext(ctx, "UPDATE assistant_switch SET enabled=? WHERE singleton=1", on); e != nil {
			return e
		}
		if !on {
			if _, err := tx.ExecContext(ctx, "DELETE FROM im_bindings"); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "DELETE FROM ticket_jobs"); err != nil {
				return err
			}
			return stopWhere(ctx, tx, "1=1")
		}
		return nil
	})
	if e == nil {
		r.disabled.Store(!on)
		if !on {
			r.interrupt("", "all")
			r.cancelReview("", "")
		}
	}
	return e
}

func (r *Runtime) avatar(ctx context.Context, w http.ResponseWriter, user int64, id string) error {
	var blob []byte
	if !validID(id) || r.store.db.QueryRowContext(ctx, "SELECT image FROM avatars WHERE id=? AND owner=?", id, user).Scan(&blob) != nil {
		return ErrNotFound
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(blob)
	return nil
}
