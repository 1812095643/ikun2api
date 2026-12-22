package domain

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// 空值兼容老版本：不改变现有通知责任方、队列及发送行为。
func (r RuleConfig) Ordinary() bool  { return r.Mode == "" || r.Mode == "normal" || r.Mode == "both" }
func (r RuleConfig) Reporting() bool { return r.Mode == "agent" || r.Mode == "both" }

type ReportPolicy struct {
	Agent         string   `json:"agent"`
	Owner         int64    `json:"owner_id,omitempty"`
	Room          string   `json:"room,omitempty"`
	Targets       []string `json:"target_ids"`
	Escalation    bool     `json:"escalation"`
	Recovery      bool     `json:"recovery"`
	RepeatMinutes int      `json:"repeat_minutes"`
}

func (p ReportPolicy) Digest() string {
	raw, _ := json.Marshal(p)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

func (r RuleConfig) validateRouting(id string) error {
	if !r.Ordinary() && !r.Reporting() && r.Mode != "off" {
		return errors.New("请选择告警方式")
	}
	if id == "U04" && (r.MinRequests < 1 || r.MinRequests > 10000 || r.ErrorPercent < 1 || r.ErrorPercent > 100 || r.WindowMinutes < 1 || r.WindowMinutes > 10 || r.HoldMinutes < 0 || r.HoldMinutes >= r.WindowMinutes) {
		return errors.New("请检查账号错误率：窗口 1–10 分钟，持续时间须小于窗口，最少 1–10000 次请求，阈值 1–100%")
	}
	if !r.Reporting() {
		return nil
	}
	p := r.Report
	if id == "L02" || id == "Q04" || r.Owner != "monitor" || p == nil || p.Agent != "meijiaoyang" && p.Agent != "zhengxiatou" {
		return errors.New("主动汇报需要由运维接管通知并指定一位助理")
	}
	if p.Room != "" && uuid.Validate(p.Room) != nil || p.Room == "" && len(p.Targets) == 0 || len(p.Targets) > 8 {
		return errors.New("请选择一个站内群聊或最多 8 个汇报对象")
	}
	if p.RepeatMinutes != 0 && (p.RepeatMinutes < 5 || p.RepeatMinutes > 1440) {
		return errors.New("持续汇报间隔应为 5–1440 分钟")
	}
	seen := map[string]bool{}
	for _, v := range p.Targets {
		if v == "" || !safeCode.MatchString(v) || seen[v] {
			return errors.New("请检查汇报对象是否重复或已移除")
		}
		seen[v] = true
	}
	return nil
}

// 只保留可验证的统计量，不把上游响应、日志、用户请求送入模型。
type RateEvidence struct {
	Account    int64     `json:"account"`
	End        time.Time `json:"end"`
	Minutes    int       `json:"minutes"`
	Requests   int       `json:"requests"`
	Failed     int       `json:"failed"`
	Previous   int       `json:"previous"`
	PrevFailed int       `json:"prev_failed"`
	MainCode   int       `json:"main_code"`
}

func (e RateEvidence) Percent() float64 {
	if e.Requests <= 0 {
		return 0
	}
	return 100 * float64(e.Failed) / float64(e.Requests)
}

const (
	ReportJob     = "agent_report"
	ReportSummary = "agent_summary"
)

type Report struct {
	TargetRevisions map[string]int `json:"target_revisions,omitempty"`
	Agent           string         `json:"agent"`
	Trigger         string         `json:"trigger"`
	PolicyHash      string         `json:"policy_hash"`
	Created         time.Time      `json:"created"`
	Advice          string         `json:"advice,omitempty"`
	ProfileVersion  int64          `json:"profile_version,omitempty"`
	ChannelVersion  int            `json:"channel_version,omitempty"`
}
