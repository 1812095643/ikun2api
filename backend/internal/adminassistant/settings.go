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

func (r *Runtime) toggle(ctx context.Context, on bool) error {
	r.decisions.Lock()
	defer r.decisions.Unlock()
	e := r.store.tx(ctx, func(tx *sql.Tx) error {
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
