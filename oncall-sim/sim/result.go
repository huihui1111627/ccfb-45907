package sim

import (
	"time"

	"oncall-sim/model"
)

// ChannelTrace 一次具体渠道通知的回放记录
type ChannelTrace struct {
	At         time.Time     `json:"at"`
	Channel    model.Channel `json:"channel"`
	PersonID   string        `json:"personId"`
	PersonName string        `json:"personName"`
	Role       string        `json:"role"`
	Hop        int           `json:"hop"`
	Delivered  bool          `json:"delivered"`
	Noticed    bool          `json:"noticed"`
	WakesUp    bool          `json:"wakesUp"`
	Night      bool          `json:"night"`
	Detail     string        `json:"detail"`
}

// HopTrace 升级链一环的汇总
type HopTrace struct {
	Hop           int            `json:"hop"`
	Role          string         `json:"role"`
	PersonIDs     []string       `json:"personIds"`
	PersonNames   []string       `json:"personNames"`
	StartedAt     time.Time      `json:"startedAt"`
	EndedAt       time.Time      `json:"endedAt"`
	Status        string         `json:"status"` // ok / failed / timeout / skipped
	Notifications []ChannelTrace `json:"notifications"`
	Detail        string         `json:"detail"`
}

// IncidentResult 一个事件（可能由多条原始告警合并而来）的推演结果
type IncidentResult struct {
	ID            string         `json:"id"`
	TeamID        string         `json:"teamId"`
	TeamName      string         `json:"teamName"`
	Severity      model.Severity `json:"severity"`
	Title         string         `json:"title"`
	FirstAt       time.Time      `json:"firstAt"`
	AlertIDs      []string       `json:"alertIds"`
	AlertCount    int            `json:"alertCount"`
	Status        string         `json:"status"` // acked / auto_resolved / unacked
	AckedAt       *time.Time     `json:"ackedAt"`
	AckBy         string         `json:"ackBy"`
	AckByName     string         `json:"ackByName"`
	AckHop        int            `json:"ackHop"`
	AckRole       string         `json:"ackRole"`
	AckChannel    model.Channel  `json:"ackChannel"`
	ConfirmMin    *float64       `json:"confirmMin"` // 从首条告警到确认的分钟数
	Stuck         bool           `json:"stuck"`
	StuckAt       *time.Time     `json:"stuckAt"`
	StuckHop      int            `json:"stuckHop"`
	StuckRole     string         `json:"stuckRole"`
	StuckDetail   string         `json:"stuckDetail"`
	RecoveredAt   *time.Time     `json:"recoveredAt"`
	Notifications []ChannelTrace `json:"notifications"`
	Hops          []HopTrace     `json:"hops"`
	Timeline      []*Event       `json:"timeline"`
}

// WakeStat 每个人夜里被叫醒（电话送达且会被注意到）的统计
type WakeStat struct {
	PersonID   string `json:"personId"`
	PersonName string `json:"personName"`
	TeamName   string `json:"teamName"`
	WakeCalls  int    `json:"wakeCalls"`
	AllCalls   int    `json:"allCalls"`
}

// KPI 一次推演的整体指标
type KPI struct {
	AlertsTotal        int     `json:"alertsTotal"`
	SuppressedCount    int     `json:"suppressedCount"`
	MergedCount        int     `json:"mergedCount"`
	IncidentsTotal     int     `json:"incidentsTotal"`
	CriticalTotal      int     `json:"criticalTotal"`
	CriticalAcked      int     `json:"criticalAcked"`
	CriticalStuck      int     `json:"criticalStuck"`
	CriticalMaxConfirm float64 `json:"criticalMaxConfirmMin"`
	CriticalAvgConfirm float64 `json:"criticalAvgConfirmMin"`
	CriticalWithin5    int     `json:"criticalWithin5Min"`
	WarningNightCalls  int     `json:"warningNightCalls"`
	TotalWakeCalls     int     `json:"totalWakeCalls"`
	Notifications      int     `json:"notifications"`
}

// SimResult 一次完整推演的输出
type SimResult struct {
	ConfigName string           `json:"configName"`
	Start      time.Time        `json:"start"`
	End        time.Time        `json:"end"`
	KPI        KPI              `json:"kpi"`
	Incidents  []IncidentResult `json:"incidents"`
	Suppressed []*Event         `json:"suppressed"`
	Events     []*Event         `json:"events"`
	WakeStats  []WakeStat       `json:"wakeStats"`
}
