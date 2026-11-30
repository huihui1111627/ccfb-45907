package data

import (
	"time"

	"oncall-sim/model"
)

var cst = time.FixedZone("CST", 8*3600)

// dt 构造 CST 时间
func dt(y, mo, d, h, mi int) time.Time {
	return time.Date(y, time.Month(mo), d, h, mi, 0, 0, cst)
}

func cb(day, night, lo, hi float64) model.ChannelBehavior {
	return model.ChannelBehavior{ProbDay: day, ProbNight: night, LatMin: lo, LatMax: hi}
}

// person 构造一个使用默认响应行为的人，override 可个别覆盖
func person(id, name, teamID, role string, beh *model.Behaviors) *model.Person {
	if beh == nil {
		beh = defaultBehaviors()
	}
	return &model.Person{
		ID: id, Name: name, TeamID: teamID, Role: role,
		Status:    model.StatusActive,
		Phone:     "1380000" + id[len(id)-4:],
		IM:        "im:" + id,
		Behaviors: *beh,
	}
}

func defaultBehaviors() *model.Behaviors {
	return &model.Behaviors{
		Message: cb(0.85, 0.35, 1, 8),
		SMS:     cb(0.8, 0.55, 1, 6),
		Call:    cb(0.95, 0.9, 0.5, 4),
	}
}

// Build 构造基准数据集。场景：2026-11-25（周三）晚 18:00 到次日 08:00 的夜班。
func Build() *model.Dataset {
	start := dt(2026, 11, 25, 18, 0)
	end := dt(2026, 11, 26, 8, 0)

	// ---------- 人员 ----------
	persons := buildPersons()

	// ---------- 团队与轮换 ----------
	teams := buildTeams()

	// ---------- 请假 / 免打扰 ----------
	leaves := []model.Leave{
		{PersonID: "g-linhao", Start: dt(2026, 11, 23, 0, 0), End: dt(2026, 11, 27, 9, 0), Reason: "年假"},
		{PersonID: "p-sunli", Start: dt(2026, 11, 26, 0, 0), End: dt(2026, 11, 26, 8, 0), Reason: "病假（次日凌晨）"},
		{PersonID: "d-yeqing", Start: dt(2026, 11, 24, 0, 0), End: dt(2026, 11, 28, 0, 0), Reason: "调休"},
	}
	unreachable := []model.Unreachable{
		// 主管在飞机上：凌晨 00:30 - 03:30 全程不可触达
		{PersonID: "p-zhengkai", Start: dt(2026, 11, 26, 0, 30), End: dt(2026, 11, 26, 3, 30), Reason: "航班 MU5102，飞行模式"},
	}

	alerts := buildAlerts(start)

	cfg := model.SimConfig{
		Name:           "现状基线（15 分钟升级 / 无抑制 / 弱合并）",
		Start:          start,
		End:            end,
		NightStartHour: 22,
		NightEndHour:   8,
		SeverityRules: map[model.Severity]*model.SeverityRule{
			model.SevCritical: {
				Channels:        []model.Channel{model.ChMessage, model.ChSMS, model.ChCall},
				ChannelTimeoutM: 15, HopTimeoutM: 45, NightCall: true,
				Hops: []string{"*"},
			},
			model.SevWarning: {
				Channels:        []model.Channel{model.ChMessage, model.ChSMS, model.ChCall},
				ChannelTimeoutM: 10, HopTimeoutM: 30, NightCall: true,
				Hops: []string{"*"},
			},
			model.SevInfo: {
				Channels:        []model.Channel{model.ChMessage},
				ChannelTimeoutM: 15, HopTimeoutM: 30, NightCall: false,
				Hops: []string{"*"},
			},
		},
		MergeWindowM:       20,
		NoisyRatePerHour:   0,
		SuppressionEnabled: false,
		SuppressionRules:   defaultSuppressionRules(),
		Seed:               20261125,
	}

	return &model.Dataset{
		Persons:     persons,
		Teams:       teams,
		Leaves:      leaves,
		Unreachable: unreachable,
		Alerts:      alerts,
		BaseConfig:  cfg,
	}
}

func defaultSuppressionRules() []model.SuppressionRule {
	return []model.SuppressionRule{
		{ID: "sup-gwlogs", Source: "gw-logs", Severity: []string{"info"}, Note: "网关日志类 info 告警直接抑制"},
		{ID: "sup-k8s", Source: "k8s-watch", Severity: []string{"info"}, Note: "K8s 巡检 info 告警抑制"},
		{ID: "sup-job", Source: "job-scheduler", Severity: []string{"info"}, Note: "调度器心跳 info 抑制"},
	}
}

func buildPersons() []*model.Person {
	// 个别人员的行为覆盖
	muted := defaultBehaviors() // 李伟：夜间手机长期静音
	muted.Message.ProbNight = 0.05
	muted.SMS.ProbNight = 0.2
	muted.Call.ProbNight = 0.15
	muted.Call.LatMin, muted.Call.LatMax = 2, 6

	sharp := defaultBehaviors() // 何军：响应很快
	sharp.Call.ProbNight = 0.98
	sharp.Call.LatMin, sharp.Call.LatMax = 0.5, 2
	sharp.Message.ProbNight = 0.7

	luochen := defaultBehaviors() // 罗晨：夜间电话基本必接
	luochen.Call.ProbNight = 0.97
	luochen.Call.LatMin, luochen.Call.LatMax = 0.5, 3

	vp := defaultBehaviors() // 副总：夜间响应偏慢
	vp.Message.ProbNight = 0.25
	vp.Call.ProbNight = 0.85
	vp.Call.LatMin, vp.Call.LatMax = 3, 9
	vp.SMS.ProbNight = 0.4

	pp := []*model.Person{
		// 支付团队 9 人
		person("p-liwei", "李伟", "payments", "支付工程师", muted),
		person("p-wangfang", "王芳", "payments", "支付工程师", nil),
		person("p-zhaolei", "赵磊", "payments", "支付工程师", nil),
		person("p-sunli", "孙莉", "payments", "支付工程师", nil),
		person("p-wujing", "吴静", "payments", "支付工程师", nil),
		person("p-qinsong", "秦松", "payments", "支付工程师", nil),
		person("p-fengna", "冯娜", "payments", "支付总监", nil),
		person("p-zhengkai", "郑凯", "payments", "团队主管", nil),
		mark(person("p-zhoujie", "周杰", "payments", "支付工程师", nil), model.StatusTransferred), // 已调岗但还在备班轮换里

		// 网关团队 8 人
		person("g-hejun", "何军", "gateway", "网关工程师", sharp),
		person("g-xumin", "徐敏", "gateway", "网关工程师", nil),
		person("g-guoyan", "郭岩", "gateway", "网关工程师", nil),
		person("g-linhao", "林浩", "gateway", "网关工程师", nil), // 本周请假却仍排主班
		person("g-mazhe", "马哲", "gateway", "网关工程师", nil),
		person("g-tangyu", "唐雨", "gateway", "网关工程师", nil),
		person("g-suyun", "苏芸", "gateway", "网关工程师", nil),
		person("g-gaolin", "高琳", "gateway", "团队主管", nil),

		// 数据平台团队 8 人
		person("d-luochen", "罗晨", "data", "数据工程师", luochen),
		person("d-hanjun", "韩君", "data", "数据工程师", nil),
		person("d-yeqing", "叶青", "data", "数据工程师", nil),
		person("d-jiawei", "贾维", "data", "数据工程师", nil),
		person("d-pengbo", "彭博", "data", "数据工程师", nil),
		person("d-dingyi", "丁一", "data", "数据工程师", nil),
		person("d-xielan", "谢兰", "data", "团队主管", nil),
		mark(person("d-caixia", "蔡霞", "data", "数据架构师", nil), model.StatusResigned), // 已离职仍挂在升级链

		// 技术副总
		person("vp-chen", "陈昊", "sre", "技术副总", vp),
	}
	return pp
}

func mark(p *model.Person, st model.PersonStatus) *model.Person {
	p.Status = st
	return p
}

func buildTeams() []*model.Team {
	payments := &model.Team{
		ID:   "payments",
		Name: "支付团队",
		// 索引 0 = 模拟当周
		Primary: [][]string{{"p-liwei"}, {"p-wangfang"}, {"p-zhaolei"}, {"p-sunli"}},
		// 当周备班仍是已调岗的周杰（排班表没改）
		Backup: [][]string{{"p-zhoujie"}, {"p-wujing"}, {"p-qinsong"}, {"p-sunli"}},
		Escalation: []model.EscalationLevel{
			{Role: "团队主管", PersonIDs: []string{"p-zhengkai"}},
			{Role: "支付总监", PersonIDs: []string{"p-fengna"}},
			{Role: "技术副总", PersonIDs: []string{"vp-chen"}},
		},
	}
	gateway := &model.Team{
		ID:      "gateway",
		Name:    "网关团队",
		Primary: [][]string{{"g-linhao"}, {"g-hejun"}, {"g-xumin"}, {"g-guoyan"}}, // 当周主班请假中
		Backup:  [][]string{{"g-mazhe"}, {"g-tangyu"}, {"g-suyun"}, {"g-xumin"}},
		Escalation: []model.EscalationLevel{
			{Role: "团队主管", PersonIDs: []string{"g-gaolin"}},
			{Role: "技术副总", PersonIDs: []string{"vp-chen"}},
		},
	}
	data := &model.Team{
		ID:      "data",
		Name:    "数据平台团队",
		Primary: [][]string{{"d-luochen"}, {"d-hanjun"}, {"d-yeqing"}, {"d-pengbo"}},
		// 第 3 周（索引 2）备班为空班
		Backup: [][]string{{"d-jiawei"}, {"d-dingyi"}, {}, {"d-hanjun"}},
		Escalation: []model.EscalationLevel{
			{Role: "团队主管", PersonIDs: []string{"d-xielan"}},
			{Role: "数据架构师", PersonIDs: []string{"d-caixia"}}, // 已离职
			{Role: "技术副总", PersonIDs: []string{"vp-chen"}},
		},
	}
	return []*model.Team{payments, gateway, data}
}
