package store

import (
	"context"
	"time"
)

const presencePrefix = "gateway-presence:"

// GatewayPresence 与采集进度分开续约。即使采集器卡住，其他副本也知道仍须检查它。
type GatewayPresence struct {
	Source  string    `json:"source_id"`
	Started time.Time `json:"started"`
	Seen    time.Time `json:"seen"`
}

func (s *Store) RecordGatewayPresence(ctx context.Context, p GatewayPresence) error {
	return s.SaveState(ctx, presencePrefix+p.Source, p)
}

func (s *Store) GatewayPresences(ctx context.Context) ([]GatewayPresence, error) {
	return readJSON[GatewayPresence](ctx, s.db, "SELECT body FROM ops_monitor_rule_state WHERE key LIKE $1 ORDER BY key", presencePrefix+"%")
}
