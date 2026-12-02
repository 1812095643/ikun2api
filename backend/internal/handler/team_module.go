package handler

import (
	"github.com/MACOS-DO/sub4api/internal/config"
	"github.com/MACOS-DO/sub4api/internal/handler/admin"
	"github.com/MACOS-DO/sub4api/internal/service"
)

type TeamHandlers struct {
	User  *TeamHandler
	Keys  *TeamAPIKeyHandler
	Admin *admin.TeamHandler
}

func ProvideTeamHandlers(repo service.TeamRepository, funding service.TeamBillingRepository, keyHooks service.TeamPlatformHooks,
	cache *service.BillingCacheService, keys *service.APIKeyService, usage *service.UsageService,
	totp *service.TotpService, users *service.UserService, cfg *config.Config) *TeamHandlers {
	keys.SetTeamRepository(repo)
	keys.SetTeamBilling(funding)
	cache.SetTeamBilling(funding)
	teams := service.NewTeamService(repo, cache, keys)
	teams.SetPlatformHooks(keyHooks)
	teams.SetEnabled(cfg.RunMode != config.RunModeSimple)
	user := &TeamHandler{teamService: teams, usageService: usage, totpService: totp, userService: users}
	return &TeamHandlers{User: user, Keys: &TeamAPIKeyHandler{team: user, keys: keys}, Admin: admin.NewTeamHandler(teams, usage)}
}
