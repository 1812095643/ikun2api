package service

import (
	"context"
	"strings"

	"github.com/MACOS-DO/sub4api/internal/setupassistant"
)

// SetupAssistant rechecks the allowlisted site settings before returning a
// cached deployment artifact. Never serve a stale ZIP on read/validation errors.
func (s *SettingService) SetupAssistant(ctx context.Context) (*setupassistant.Bundle, error) {
	if s == nil || s.cfg == nil || s.settingRepo == nil {
		return nil, nil
	}
	policy := s.cfg.SetupAssistant
	if policy.GeneralGroupID == 0 && policy.ImageGroupID == 0 && policy.PreferredGroupID == 0 {
		return nil, nil
	}
	m, err := s.settingRepo.GetMultiple(ctx, []string{SettingKeySiteName, SettingKeyFrontendURL, SettingKeyAPIBaseURL, SettingKeyHideCcsImportButton})
	if err != nil {
		return nil, err
	}
	if m[SettingKeyHideCcsImportButton] == "true" {
		return nil, nil
	}
	front := strings.TrimSpace(m[SettingKeyFrontendURL])
	if front == "" {
		front = s.cfg.Server.FrontendURL
	}
	src := setupassistant.Settings{
		SiteName: s.getStringOrDefault(m, SettingKeySiteName, DefaultSiteName),
		Frontend: front, Gateway: m[SettingKeyAPIBaseURL], Policy: policy,
	}
	if b := s.setupBundle.Load(); b != nil && b.Source == src {
		return b, nil
	}
	b, err := setupassistant.Build(src)
	if err != nil {
		return nil, err
	}
	s.setupBundle.Store(b)
	return b, nil
}
