package service

import (
	"context"
	"time"

	"github.com/MACOS-DO/sub4api/internal/pkg/logger"
)

// 每分钟分批清理过期证据，读取则在到期时立即失效。
func (s *OpenAIGatewayService) startResponsesWebSearchReplayCleanup() {
	if s.responsesWebSearchReplayRepository == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.responsesWebSearchReplayCancel = cancel
	s.responsesWebSearchReplayDone = make(chan struct{})
	go func() {
		defer close(s.responsesWebSearchReplayDone)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			batchCtx, batchCancel := context.WithTimeout(ctx, 5*time.Second)
			_, err := s.responsesWebSearchReplayRepository.DeleteExpired(batchCtx, 1000)
			batchCancel()
			if err != nil && ctx.Err() == nil {
				logger.LegacyPrintf("service.responses_websearch", "expired replay cleanup failed: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

func (s *OpenAIGatewayService) StopResponsesWebSearchReplayCleanup() {
	if s != nil && s.responsesWebSearchReplayCancel != nil {
		s.responsesWebSearchReplayCancel()
		<-s.responsesWebSearchReplayDone
	}
}
