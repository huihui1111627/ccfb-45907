package data

import (
	"time"

	"oncall-sim/model"
)

const hour = time.Hour

// fixedRosterPatches 修正基线排班里所有“发不到人”的问题：
// 调岗/离职/请假/空班/飞行窗口的兜底。
func fixedRosterPatches(week string) []model.RosterOverride {
	patches := []model.RosterOverride{
		// 支付团队：备班从已调岗的周杰换成吴静；主管加副主管兜底（飞行窗口）
		{TeamID: "payments", Slot: "backup", Week: week, PersonIDs: []string{"p-wujing"}, Note: "周杰已调岗，改派吴静"},
		{TeamID: "payments", Slot: "escalation:团队主管", Week: week, PersonIDs: []string{"p-zhengkai", "p-qinsong"}, Note: "主管航班窗口加秦松兜底"},
		// 网关团队：林浩年假，主班临时换何军
		{TeamID: "gateway", Slot: "primary", Week: week, PersonIDs: []string{"g-hejun"}, Note: "林浩年假，何军代班"},
		// 数据平台：空班补丁一；架构师已离职，升级链改彭博
		{TeamID: "data", Slot: "backup", Week: week, PersonIDs: []string{"d-jiawei"}, Note: "补齐空班"},
		{TeamID: "data", Slot: "escalation:数据架构师", Week: week, PersonIDs: []string{"d-pengbo"}, Note: "蔡霞已离职，彭博接替"},
	}
	// 轮换表后续周的问题也要修：第 4 周备班仍是调岗的周杰，第 3 周备班空班
	patches = append(patches,
		model.RosterOverride{
			TeamID: "payments", Slot: "backup", Week: "2026-W51",
			PersonIDs: []string{"p-wujing"}, Note: "轮换表第 4 周：周杰调岗，改派吴静",
		},
		model.RosterOverride{
			TeamID: "data", Slot: "backup", Week: "2026-W50",
			PersonIDs: []string{"d-dingyi"}, Note: "轮换表第 3 周空班，丁一补上",
		},
	)
	return patches
}

// CloneConfig 深拷贝一份配置，避免场景之间共享 map/slice
func CloneConfig(c model.SimConfig) model.SimConfig {
	out := c
	out.SeverityRules = map[model.Severity]*model.SeverityRule{}
	for k, v := range c.SeverityRules {
		cp := *v
		cp.Channels = append([]model.Channel(nil), v.Channels...)
		cp.Hops = append([]string(nil), v.Hops...)
		out.SeverityRules[k] = &cp
	}
	out.SuppressionRules = append([]model.SuppressionRule(nil), c.SuppressionRules...)
	out.RosterPatches = append([]model.RosterOverride(nil), c.RosterPatches...)
	return out
}

// TunedConfig 问题 3：缩短升级间隔、调整渠道顺序、开启合并抑制限流，排班同步修正。
func TunedConfig(base model.SimConfig) model.SimConfig {
	cfg := CloneConfig(base)
	cfg.Name = "调优版（5 分钟升级 / 强合并限流 / 排班修正）"
	cfg.MergeWindowM = 10
	cfg.NoisyRatePerHour = 3
	cfg.SuppressionEnabled = true
	cfg.RosterPatches = fixedRosterPatches(model.ISOWeek(base.Start.Add(2 * hour)))
	cfg.SeverityRules = map[model.Severity]*model.SeverityRule{
		model.SevCritical: {
			Channels:        []model.Channel{model.ChCall, model.ChSMS, model.ChMessage},
			ChannelTimeoutM: 5, HopTimeoutM: 10, NightCall: true,
			Hops: []string{"*"}, ParallelChannels: false, AckGraceM: 1,
		},
		model.SevWarning: {
			Channels:        []model.Channel{model.ChMessage, model.ChSMS},
			ChannelTimeoutM: 5, HopTimeoutM: 10, NightCall: true,
			Hops: []string{"主班", "备班"}, AckGraceM: 1,
		},
		model.SevInfo: {
			Channels:        []model.Channel{model.ChMessage},
			ChannelTimeoutM: 10, HopTimeoutM: 20, NightCall: false,
			Hops: []string{"主班"},
		},
	}
	return cfg
}

// StrategyConfig 问题 4：严重告警 5 分钟内确认（三渠道并行 + 2 分钟升级），
// 普通/低级别告警夜里一律不打电话。
func StrategyConfig(base model.SimConfig) model.SimConfig {
	cfg := CloneConfig(base)
	cfg.Name = "目标策略（严重告警三渠道并行/1.5 分钟升级，夜里普通告警不打电话）"
	cfg.MergeWindowM = 10
	cfg.NoisyRatePerHour = 3
	cfg.SuppressionEnabled = true
	cfg.RosterPatches = fixedRosterPatches(model.ISOWeek(base.Start.Add(2 * hour)))
	cfg.SeverityRules = map[model.Severity]*model.SeverityRule{
		model.SevCritical: {
			// 三渠道并行，每环只等 1.5 分钟：主班静音/没看见时立即升级，
			// 备班、主管在 5 分钟 SLA 内都能接到电话；2 分钟升级宽限保证正在处理的人确认不丢
			Channels:        []model.Channel{model.ChCall, model.ChSMS, model.ChMessage},
			ChannelTimeoutM: 1.5, HopTimeoutM: 1.5, NightCall: true,
			Hops: []string{"*"}, ParallelChannels: true, AckGraceM: 2,
		},
		model.SevWarning: {
			Channels:        []model.Channel{model.ChMessage, model.ChSMS},
			ChannelTimeoutM: 10, HopTimeoutM: 20, NightCall: false,
			Hops: []string{"主班", "备班"}, AckGraceM: 2,
		},
		model.SevInfo: {
			Channels:        []model.Channel{model.ChMessage},
			ChannelTimeoutM: 15, HopTimeoutM: 30, NightCall: false,
			Hops: []string{"主班"},
		},
	}
	return cfg
}
