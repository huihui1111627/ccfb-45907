package model

import "time"

// Severity 告警级别
type Severity string

const (
	SevCritical Severity = "critical"
	SevWarning  Severity = "warning"
	SevInfo     Severity = "info"
)

// Channel 通知渠道
type Channel string

const (
	ChMessage Channel = "message"
	ChSMS     Channel = "sms"
	ChCall    Channel = "call"
)

func (c Channel) Label() string {
	switch c {
	case ChMessage:
		return "消息"
	case ChSMS:
		return "短信"
	case ChCall:
		return "电话"
	}
	return string(c)
}

// PersonStatus 人员状态
type PersonStatus string

const (
	StatusActive      PersonStatus = "active"
	StatusTransferred PersonStatus = "transferred" // 已调岗
	StatusResigned    PersonStatus = "resigned"    // 已离职
)

// Person 一个值班人员
type Person struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	TeamID    string       `json:"teamId"`
	Role      string       `json:"role"`
	Status    PersonStatus `json:"status"`
	Phone     string       `json:"phone"`
	IM        string       `json:"im"`
	Behaviors Behaviors    `json:"behaviors"`
}

// Behaviors 不同渠道下的响应概率与耗时分布（分钟）。
// 概率按白天/夜间分别给出；耗时取 [Min,Max] 之间的均匀分布。
type Behaviors struct {
	Message ChannelBehavior `json:"message"`
	SMS     ChannelBehavior `json:"sms"`
	Call    ChannelBehavior `json:"call"`
}

type ChannelBehavior struct {
	ProbDay   float64 `json:"probDay"`
	ProbNight float64 `json:"probNight"`
	LatMin    float64 `json:"latMin"`
	LatMax    float64 `json:"latMax"`
}

// TimeRange 请假/免打扰区间，半开 [Start, End)
type TimeRange struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (tr TimeRange) Contains(t time.Time) bool {
	return !t.Before(tr.Start) && t.Before(tr.End)
}

// Leave 请假记录
type Leave struct {
	PersonID string    `json:"personId"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Reason   string    `json:"reason"`
}

// Unreachable 免打扰/不可触达窗口（如飞机上），所有渠道均失败
type Unreachable struct {
	PersonID string    `json:"personId"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	Reason   string    `json:"reason"`
}

// EscalationLevel 升级链的一环：角色 + 候选人员
type EscalationLevel struct {
	Role      string   `json:"role"`
	PersonIDs []string `json:"personIds"`
}

// Team 团队：按 ISO 周轮换的主班/备班 + 固定升级链
type Team struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Primary    [][]string        `json:"primary"`    // 按周轮换的主班，每个元素是一周的候选（通常 1 人）
	Backup     [][]string        `json:"backup"`     // 按周轮换的备班
	Escalation []EscalationLevel `json:"escalation"` // 主班、备班之后的升级链
}

// RosterOverride 临时换班
type RosterOverride struct {
	TeamID    string   `json:"teamId"`
	Slot      string   `json:"slot"` // primary / backup
	Week      string   `json:"week"` // ISO 周，如 2026-W48
	PersonIDs []string `json:"personIds"`
	Note      string   `json:"note"`
}

// EffectiveRoster 某一时刻实际生效的值班安排
type EffectiveRoster struct {
	Time       time.Time
	Week       string
	WeekIndex  int
	Primary    []string
	Backup     []string
	Escalation []EscalationLevel
}

// Alert 原始告警
type Alert struct {
	ID         string    `json:"id"`
	Source     string    `json:"source"`
	TeamID     string    `json:"teamId"`
	Severity   Severity  `json:"severity"`
	Title      string    `json:"title"`
	FiredAt    time.Time `json:"firedAt"`
	Kind       string    `json:"kind"`       // fire / recovery
	RecoversID string    `json:"recoversId"` // 恢复类告警对应原始告警 ID
}

// SuppressionRule 抑制规则：匹配 Source（前缀）与级别的告警直接抑制
type SuppressionRule struct {
	ID       string   `json:"id"`
	Source   string   `json:"source"` // 前缀匹配，"*" 匹配全部
	Severity []string `json:"severity"`
	Note     string   `json:"note"`
}

// SeverityRule 某个级别告警的通知编排
type SeverityRule struct {
	Channels         []Channel `json:"channels"`         // 渠道顺序
	ChannelTimeoutM  float64   `json:"channelTimeoutM"`  // 单渠道等待确认的分钟数
	Hops             []string  `json:"hops"`             // 升级链角色顺序
	HopTimeoutM      float64   `json:"hopTimeoutM"`      // 一环（人）的总等待分钟数
	NightCall        bool      `json:"nightCall"`        // 夜间是否允许打电话
	ParallelChannels bool      `json:"parallelChannels"` // true=同环所有渠道同时发；false=按顺序逐个发
	AckGraceM        float64   `json:"ackGraceM"`        // 升级宽限：升级后多少分钟内，上一环人员的确认仍然有效
}

// SimConfig 一次推演的全部可调参数
type SimConfig struct {
	Name               string                     `json:"name"`
	Start              time.Time                  `json:"start"`
	End                time.Time                  `json:"end"`
	NightStartHour     int                        `json:"nightStartHour"` // 夜间开始（小时，24h）
	NightEndHour       int                        `json:"nightEndHour"`
	SeverityRules      map[Severity]*SeverityRule `json:"severityRules"`
	MergeWindowM       float64                    `json:"mergeWindowM"`     // 同源同级合并窗口（分钟），0 表示不合并
	NoisyRatePerHour   int                        `json:"noisyRatePerHour"` // 吵闹源每小时放行条数，0 表示不限流
	SuppressionEnabled bool                       `json:"suppressionEnabled"`
	SuppressionRules   []SuppressionRule          `json:"suppressionRules"`
	RosterPatches      []RosterOverride           `json:"rosterPatches"` // 在基准排班之上叠加的临时换班
	Seed               int64                      `json:"seed"`
}

// Dataset 基准数据集：人、团队、请假、告警、规则
type Dataset struct {
	Persons     []*Person     `json:"persons"`
	Teams       []*Team       `json:"teams"`
	Leaves      []Leave       `json:"leaves"`
	Unreachable []Unreachable `json:"unreachable"`
	Alerts      []*Alert      `json:"alerts"`
	BaseConfig  SimConfig     `json:"baseConfig"`
}
