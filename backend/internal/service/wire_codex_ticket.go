package service

import (
	"context"
	"github.com/MACOS-DO/sub4api/internal/config"
	"time"
)

// Construct the harvester only after history and proxy settings are available.
func ProvideOpenAIGatewayService(
	accountRepo AccountRepository,
	usageLogRepo UsageLogRepository,
	usageBillingRepo UsageBillingRepository,
	userRepo UserRepository,
	userSubRepo UserSubscriptionRepository,
	userGroupRateRepo UserGroupRateRepository,
	cache GatewayCache,
	cfg *config.Config,
	schedulerSnapshot *SchedulerSnapshotService,
	concurrencyService *ConcurrencyService,
	billingService *BillingService,
	rateLimitService *RateLimitService,
	billingCacheService *BillingCacheService,
	httpUpstream HTTPUpstream,
	deferredService *DeferredService,
	openAITokenProvider *OpenAITokenProvider,
	grokTokenProvider *GrokTokenProvider,
	resolver *ModelPricingResolver,
	channelService *ChannelService,
	balanceNotifyService *BalanceNotifyService,
	settingService *SettingService,
	userPlatformQuotaRepo UserPlatformQuotaRepository,
	history CodexTicketAttemptRepository,
	proxyLatencyCache ProxyLatencyCache,
	proxyProber ProxyExitInfoProber,
	replay ResponsesWebSearchReplayRepository,
	sessionLimitCache SessionLimitCache,
) *OpenAIGatewayService {
	s := NewOpenAIGatewayService(accountRepo, usageLogRepo, usageBillingRepo, userRepo,
		userSubRepo, userGroupRateRepo, cache, cfg, schedulerSnapshot, concurrencyService,
		billingService, rateLimitService, billingCacheService, httpUpstream, deferredService,
		openAITokenProvider, grokTokenProvider, resolver, channelService, balanceNotifyService,
		settingService, userPlatformQuotaRepo)
	s.SetCodexTicketHistory(history)
	s.sessionLimitCache = sessionLimitCache
	s.responsesWebSearchReplayRepository = replay
	s.startResponsesWebSearchReplayCleanup()
	s.requestTimezoneResolver = NewOpenAIRequestTimezoneResolver(settingService, proxyLatencyCache, proxyProber)
	// 运行时封住旧配置：即使数据库或环境变量仍开启，也不打票、不注入票据。
	s.openaiCodexTicketSuspended = !CodexTicketFeatureEnabled
	if settingService != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = settingService.LoadModelTraceBank(ctx)
		cancel()
	}
	if CodexTicketFeatureEnabled {
		s.StartOpenAICodexTicketHarvester()
	}
	return s
}

func (s *OpenAIGatewayService) SetCodexTicketHistory(history CodexTicketAttemptRepository) {
	s.openaiCodexTicketHistory = history
	s.openaiCodexTicketLifecycle, _ = history.(CodexTicketLifecycleRepository)
}
