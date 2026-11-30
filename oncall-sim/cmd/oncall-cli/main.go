package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"oncall-sim/data"
	"oncall-sim/model"
	"oncall-sim/sim"
)

func main() {
	preset := flag.String("preset", "all", "baseline / tuned / strategy / all")
	flag.Parse()

	ds := data.Build()
	configs := map[string]model.SimConfig{
		"baseline": ds.BaseConfig,
		"tuned":    data.TunedConfig(ds.BaseConfig),
		"strategy": data.StrategyConfig(ds.BaseConfig),
	}
	order := []string{"baseline", "tuned", "strategy"}
	if *preset != "all" {
		order = []string{*preset}
	}

	for _, key := range order {
		cfg := configs[key]
		res := sim.Run(ds, cfg)
		findings := sim.ValidateRoster(ds, cfg.RosterPatches)
		printReport(key, cfg, res, findings)
	}
}

func printReport(key string, cfg model.SimConfig, res *sim.SimResult, findings []sim.Finding) {
	var b strings.Builder
	fmt.Fprintf(&b, "================ 场景：%s ================\n", cfg.Name)
	fmt.Fprintf(&b, "窗口 %s ~ %s\n", res.Start.Format("01-02 15:04"), res.End.Format("01-02 15:04"))
	k := res.KPI
	fmt.Fprintf(&b, "原始告警 %d | 抑制 %d | 合并 %d | 事件 %d | 通知发送 %d\n",
		k.AlertsTotal, k.SuppressedCount, k.MergedCount, k.IncidentsTotal, k.Notifications)
	fmt.Fprintf(&b, "严重告警 %d 条：已确认 %d，卡住 %d，5 分钟内确认 %d；确认耗时 平均 %.1f / 最长 %.1f 分钟\n",
		k.CriticalTotal, k.CriticalAcked, k.CriticalStuck, k.CriticalWithin5,
		k.CriticalAvgConfirm, k.CriticalMaxConfirm)
	fmt.Fprintf(&b, "夜间叫醒电话 %d 通；普通告警夜间电话 %d 通\n\n", k.TotalWakeCalls, k.WarningNightCalls)

	b.WriteString("--- 严重/普通事件确认明细 ---\n")
	for _, inc := range res.Incidents {
		if inc.Severity == model.SevInfo {
			continue
		}
		switch inc.Status {
		case "acked":
			fmt.Fprintf(&b, "[%s] %s %s 于 %s 确认，耗时 %.1f 分钟（第 %d 环 %s，%s），合并告警 %d 条\n",
				strings.ToUpper(string(inc.Severity)), inc.ID, inc.AckByName,
				inc.AckedAt.Format("15:04"), *inc.ConfirmMin, inc.AckHop+1, inc.AckRole,
				inc.AckChannel.Label(), inc.AlertCount)
		case "auto_resolved":
			fmt.Fprintf(&b, "[%s] %s 无人确认，%s 自动恢复（挂起 %.0f 分钟）\n",
				strings.ToUpper(string(inc.Severity)), inc.ID,
				inc.RecoveredAt.Format("15:04"), inc.RecoveredAt.Sub(inc.FirstAt).Minutes())
		default:
			fmt.Fprintf(&b, "[%s] %s 卡住未确认，卡在第 %d 环「%s」：%s\n",
				strings.ToUpper(string(inc.Severity)), inc.ID, inc.StuckHop+1, inc.StuckRole, inc.StuckDetail)
		}
	}

	b.WriteString("\n--- 夜间叫醒统计 ---\n")
	for _, w := range res.WakeStats {
		fmt.Fprintf(&b, "%s（%s）：叫醒 %d 次 / 夜间电话 %d 通\n", w.PersonName, w.TeamName, w.WakeCalls, w.AllCalls)
	}

	b.WriteString("\n--- 排班检查 ---\n")
	if len(findings) == 0 {
		b.WriteString("无问题\n")
	}
	errN, warnN := 0, 0
	for _, f := range findings {
		mark := "⚠️"
		if f.Level == sim.FindingError {
			mark = "❌"
			errN++
		} else {
			warnN++
		}
		fmt.Fprintf(&b, "%s [%s] %s\n", mark, f.TeamName, f.Detail)
	}
	fmt.Fprintf(&b, "合计：错误 %d，警告 %d\n", errN, warnN)
	fmt.Fprintln(&b)
	fmt.Fprint(os.Stdout, b.String())
}
