package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/logger"
	"github.com/MACOS-DO/sub4api/internal/pkg/modeltracev6"
)

const modelTraceDiagnosticBankFile = "data/unified_bank.json"
const modelTraceDiagnosticHead = "https://api.github.com/repos/xqy2006/ModelTrace/commits?path=data%2Funified_bank.json&per_page=1"
const modelTraceDiagnosticSyncInterval = time.Hour
const modelTraceBankMaxBytes = 8 << 20

type modelTraceDiagnosticSnapshot struct {
	bank      *modeltracev6.Bank
	commit    string
	updatedAt time.Time
}

type modelTraceDiagnosticCheck struct {
	at     time.Time
	failed bool
}

type ModelTraceFingerprintInfo struct {
	Commit           string     `json:"commit"`
	Models           []string   `json:"models"`
	DiagnosticModels []string   `json:"diagnostic_models"`
	Source           string     `json:"source"`
	LastCheckedAt    *time.Time `json:"last_checked_at,omitempty"`
	LastUpdatedAt    *time.Time `json:"last_updated_at,omitempty"`
	CheckFailed      bool       `json:"check_failed"`
}

type modelTraceStoredDiagnosticBank struct {
	Commit    string          `json:"commit"`
	UpdatedAt time.Time       `json:"updated_at"`
	Data      json.RawMessage `json:"data"`
}

var modelTraceDiagnosticActive atomic.Pointer[modelTraceDiagnosticSnapshot]
var modelTraceDiagnosticLastCheck atomic.Pointer[modelTraceDiagnosticCheck]
var modelTraceDiagnosticSyncGate = make(chan struct{}, 1)
var modelTraceDiagnosticHTTP = &http.Client{
	Timeout: 20 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func ModelTraceDiagnosticInfo() (ModelTraceFingerprintInfo, error) {
	snapshot := modelTraceDiagnosticActive.Load()
	info := ModelTraceFingerprintInfo{Source: "bundled"}
	if snapshot != nil {
		info.Commit, info.Source = snapshot.commit, "synced"
		info.Models = snapshot.bank.Models("gpt")
		if !snapshot.updatedAt.IsZero() {
			info.LastUpdatedAt = &snapshot.updatedAt
		}
	} else {
		var err error
		info.Models, err = ModelTraceGPTModels()
		if err != nil {
			return ModelTraceFingerprintInfo{}, err
		}
		info.Commit = ModelTraceBankCommit()
		if info.Commit != modelTraceFallbackCommit {
			info.Source = "cached"
		}
	}
	info.DiagnosticModels = modelTraceDiagnosticChoices(info.Models)
	if check := modelTraceDiagnosticLastCheck.Load(); check != nil {
		info.LastCheckedAt, info.CheckFailed = &check.at, check.failed
	}
	return info, nil
}

func (s *SettingService) loadModelTraceDiagnosticBank(ctx context.Context) error {
	if s == nil || s.settingRepo == nil {
		return ErrSettingNotFound
	}
	raw, err := s.settingRepo.GetValue(ctx, SettingKeyModelTraceDiagnosticBank)
	if err != nil {
		return err
	}
	var saved modelTraceStoredDiagnosticBank
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return err
	}
	snapshot, err := parseModelTraceDiagnosticBank(ctx, saved)
	if err != nil {
		return err
	}
	modelTraceDiagnosticActive.CompareAndSwap(nil, snapshot)
	return nil
}

func (s *SettingService) runModelTraceDiagnosticSync(ctx context.Context, ready chan<- struct{}) {
	loadCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	err := s.loadModelTraceDiagnosticBank(loadCtx)
	cancel()
	if err != nil && !errors.Is(err, ErrSettingNotFound) && ctx.Err() == nil {
		logger.LegacyPrintf("service.modeltrace", "saved_bank_invalid: err=%v", err)
	}
	close(ready)
	for ctx.Err() == nil {
		if err := s.RefreshModelTraceDiagnostics(ctx); err != nil && ctx.Err() == nil {
			logger.LegacyPrintf("service.modeltrace", "sync_failed_keep_last_good: err=%v", err)
		}
		timer := time.NewTimer(modelTraceDiagnosticSyncInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func parseModelTraceDiagnosticBank(ctx context.Context, saved modelTraceStoredDiagnosticBank) (*modelTraceDiagnosticSnapshot, error) {
	if !modelTraceCommitPattern.MatchString(saved.Commit) || len(saved.Data) > modelTraceBankMaxBytes {
		return nil, errors.New("invalid ModelTrace snapshot metadata")
	}
	bank, err := modeltracev6.New(ctx, saved.Data)
	if err != nil {
		return nil, err
	}
	if len(bank.Models("gpt")) == 0 {
		return nil, errors.New("ModelTrace snapshot has no GPT models")
	}
	return &modelTraceDiagnosticSnapshot{bank: bank, commit: saved.Commit, updatedAt: saved.UpdatedAt}, nil
}

// RefreshModelTraceDiagnostics 只更新诊断数据，不触发模型调用，不更改账号和管理员设置。
func (s *SettingService) RefreshModelTraceDiagnostics(ctx context.Context) error {
	return s.refreshModelTraceDiagnostics(ctx, fetchModelTraceDiagnosticAsset)
}

func (s *SettingService) refreshModelTraceDiagnostics(ctx context.Context, fetch func(context.Context, string, int64) ([]byte, error)) (err error) {
	if s == nil || s.settingRepo == nil {
		return ErrSettingNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, 50*time.Second)
	defer cancel()
	select {
	case modelTraceDiagnosticSyncGate <- struct{}{}:
		defer func() { <-modelTraceDiagnosticSyncGate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() {
		modelTraceDiagnosticLastCheck.Store(&modelTraceDiagnosticCheck{at: time.Now().UTC(), failed: err != nil})
	}()

	metadata, err := fetch(ctx, modelTraceDiagnosticHead, 128<<10)
	if err != nil {
		return err
	}
	var commits []struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(metadata, &commits); err != nil {
		return err
	}
	if len(commits) != 1 || !modelTraceCommitPattern.MatchString(commits[0].SHA) {
		return errors.New("invalid ModelTrace source version")
	}
	commit := commits[0].SHA
	if current := modelTraceDiagnosticActive.Load(); current != nil && current.commit == commit {
		return nil
	}

	data, err := fetch(ctx, modelTraceRawEndpoint+commit+"/"+modelTraceDiagnosticBankFile, modelTraceBankMaxBytes)
	if err != nil {
		return err
	}
	saved := modelTraceStoredDiagnosticBank{Commit: commit, UpdatedAt: time.Now().UTC(), Data: data}
	snapshot, err := parseModelTraceDiagnosticBank(ctx, saved)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	// 数据和版本落库成功后再一次性启用；下载、校验或保存失败均不替换旧库。
	if err := s.settingRepo.Set(ctx, SettingKeyModelTraceDiagnosticBank, string(encoded)); err != nil {
		return err
	}
	modelTraceDiagnosticActive.Store(snapshot)
	return nil
}

func fetchModelTraceDiagnosticAsset(ctx context.Context, url string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "ikun2api-modeltrace-sync")
	res, err := modelTraceDiagnosticHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ModelTrace source returned HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err == nil && int64(len(data)) > maxBytes {
		return nil, errors.New("ModelTrace source exceeds size limit")
	}
	return data, err
}
