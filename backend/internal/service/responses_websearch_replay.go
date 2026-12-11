package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"
)

// ResponsesWebSearchReplayRecord 只保存已执行的工具调用、结果和续接关联，首次写入时确定过期时间。
type ResponsesWebSearchReplayRecord struct {
	ID          string
	Call        json.RawMessage
	Result      json.RawMessage
	Pending     []json.RawMessage
	Alias       string
	Fingerprint [sha256.Size]byte
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// ResponsesWebSearchReplayRepository 将找不到记录与读取故障分开返回。
type ResponsesWebSearchReplayRepository interface {
	Put(context.Context, string, string, ResponsesWebSearchReplayRecord) error
	Get(context.Context, string, string) (*ResponsesWebSearchReplayRecord, error)
	FindByFingerprint(context.Context, string, [sha256.Size]byte) ([]ResponsesWebSearchReplayRecord, error)
	DeleteExpired(context.Context, int) (int64, error)
}

type responsesWebSearchStorageError struct{ cause error }

func (e *responsesWebSearchStorageError) Error() string {
	return "web search evidence storage unavailable"
}
func (e *responsesWebSearchStorageError) Unwrap() error { return e.cause }

type hostedSearchEvidence struct {
	ctx  context.Context
	repo ResponsesWebSearchReplayRepository
}

func (s hostedSearchEvidence) put(scope, id string, entry responsesWebSearchReplayEntry) error {
	if scope == "" || id == "" {
		return &responsesWebSearchStorageError{cause: errors.New("missing replay repository or authenticated scope")}
	}
	if s.repo == nil {
		putResponsesWebSearchReplay(scope, id, entry)
		return nil
	}
	data := ResponsesWebSearchReplayRecord{Call: entry.call, Result: entry.result, Pending: entry.pending, Alias: entry.alias, Fingerprint: entry.fingerprint}
	// 搜索已经执行，客户端断线也应在有限时间内完成证据写入。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), 5*time.Second)
	defer cancel()
	if err := s.repo.Put(ctx, scope, id, data); err != nil {
		return &responsesWebSearchStorageError{cause: err}
	}
	return nil
}

func (s hostedSearchEvidence) get(scope, id string) (*responsesWebSearchReplayEntry, error) {
	if scope == "" || id == "" {
		return nil, nil
	}
	if s.repo != nil {
		entry, err := s.repo.Get(s.ctx, scope, id)
		if err != nil {
			return nil, &responsesWebSearchStorageError{cause: err}
		}
		if entry != nil {
			return restoredHostedSearchEvidence(entry), nil
		}
	}
	// 兼容原进程已保存的旧证据，其原有一小时时限不变；数据库失败绝不降级为未命中。
	if old, ok := getResponsesWebSearchReplay(scope, id); ok {
		return &old, nil
	}
	return nil, nil
}

func restoredHostedSearchEvidence(v *ResponsesWebSearchReplayRecord) *responsesWebSearchReplayEntry {
	return &responsesWebSearchReplayEntry{call: v.Call, result: v.Result, pending: v.Pending, alias: v.Alias, fingerprint: v.Fingerprint, expires: v.ExpiresAt}
}

func (s hostedSearchEvidence) match(scope string, item json.RawMessage) (responsesWebSearchReplayEntry, error) {
	if s.repo == nil || scope == "" {
		return getResponsesWebSearchReplayWithoutID(scope, item)
	}
	fingerprint, err := responsesWebSearchFingerprint(item)
	if err != nil {
		return responsesWebSearchReplayEntry{}, err
	}
	matches, err := s.repo.FindByFingerprint(s.ctx, scope, fingerprint)
	if err != nil {
		return responsesWebSearchReplayEntry{}, &responsesWebSearchStorageError{cause: err}
	}
	old, legacyErr := getResponsesWebSearchReplayWithoutID(scope, item)
	if len(matches) == 0 {
		return old, legacyErr
	}
	if len(matches) > 1 || !errors.Is(legacyErr, errResponsesWebSearchReplayNotFound) {
		return responsesWebSearchReplayEntry{}, errors.New("gateway web search history without an id is ambiguous; resend the original search item id")
	}
	return *restoredHostedSearchEvidence(&matches[0]), nil
}
