package sim

import (
	"testing"

	"oncall-sim/data"
	"oncall-sim/model"
)

// TestConfirmTimeReconcilesWithEvents 验证每个已确认事件报告的确认时间，
// 都能从时间线里的“被接受的 ACK 事件”精确还原——页面数字与逐个通知事件严格一致。
func TestConfirmTimeReconcilesWithEvents(t *testing.T) {
	ds := data.Build()
	for _, tc := range []struct {
		name string
		cfg  model.SimConfig
	}{
		{"baseline", ds.BaseConfig},
		{"tuned", data.TunedConfig(ds.BaseConfig)},
		{"strategy", data.StrategyConfig(ds.BaseConfig)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Run(ds, tc.cfg)
			for _, inc := range res.Incidents {
				if inc.Status != "acked" {
					continue
				}
				// 从时间线找被接受的 ACK
				var ackAt = inc.FirstAt
				found := false
				for _, ev := range inc.Timeline {
					if ev.Type == EvAck && ev.Accepted {
						ackAt = ev.At
						found = true
						if ev.PersonID != inc.AckBy {
							t.Fatalf("%s: ACK 人员不一致 %s != %s", inc.ID, ev.PersonID, inc.AckBy)
						}
					}
				}
				if !found {
					t.Fatalf("%s: 状态为已确认但时间线没有被接受的 ACK 事件", inc.ID)
				}
				if !ackAt.Equal(*inc.AckedAt) {
					t.Fatalf("%s: 确认时间不一致 %v != %v", inc.ID, ackAt, *inc.AckedAt)
				}
				want := ackAt.Sub(inc.FirstAt).Minutes()
				if inc.ConfirmMin == nil || diff(*inc.ConfirmMin, want) > 0.01 {
					t.Fatalf("%s: 确认耗时不一致 %v != %v", inc.ID, inc.ConfirmMin, want)
				}
			}
		})
	}
}

// TestWakeStatsReconcileWithEvents 叫醒/电话统计必须能从事件表独立重算出来
func TestWakeStatsReconcileWithEvents(t *testing.T) {
	ds := data.Build()
	for _, tc := range []struct {
		name string
		cfg  model.SimConfig
	}{
		{"baseline", ds.BaseConfig},
		{"tuned", data.TunedConfig(ds.BaseConfig)},
		{"strategy", data.StrategyConfig(ds.BaseConfig)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Run(ds, tc.cfg)
			// 从事件表独立重算（只统计送达的电话，未送达的没有具体接收人）
			wakeWant := map[string]int{}
			callWant := map[string]int{}
			for _, ev := range res.Events {
				if ev.Type != EvSend || ev.Channel != model.ChCall || !ev.Night || !ev.Delivered {
					continue
				}
				callWant[ev.PersonID]++
				if ev.WakesUp {
					wakeWant[ev.PersonID]++
				}
			}
			wakeGot := map[string]int{}
			callGot := map[string]int{}
			var total int
			for _, w := range res.WakeStats {
				wakeGot[w.PersonID] = w.WakeCalls
				callGot[w.PersonID] = w.AllCalls
				total += w.WakeCalls
			}
			if len(callGot) != len(callWant) {
				t.Fatalf("夜间接电话人数不一致 got=%d want=%d", len(callGot), len(callWant))
			}
			for pid, n := range callWant {
				if callGot[pid] != n {
					t.Fatalf("%s 夜间电话数 got=%d want=%d", pid, callGot[pid], n)
				}
			}
			for pid, n := range wakeWant {
				if wakeGot[pid] != n {
					t.Fatalf("%s 叫醒次数 got=%d want=%d", pid, wakeGot[pid], n)
				}
			}
			if total != res.KPI.TotalWakeCalls {
				t.Fatalf("叫醒总数 %d != KPI %d", total, res.KPI.TotalWakeCalls)
			}
		})
	}
}

// TestStrategyMeetsSLA 目标策略：全部严重告警 5 分钟内确认，普通告警夜里零电话
func TestStrategyMeetsSLA(t *testing.T) {
	ds := data.Build()
	res := Run(ds, data.StrategyConfig(ds.BaseConfig))
	if res.KPI.CriticalTotal == 0 {
		t.Fatal("没有严重告警，无法验证 SLA")
	}
	if res.KPI.CriticalWithin5 != res.KPI.CriticalTotal {
		t.Fatalf("严重告警未全部在 5 分钟内确认：%d/%d", res.KPI.CriticalWithin5, res.KPI.CriticalTotal)
	}
	if res.KPI.WarningNightCalls != 0 {
		t.Fatalf("普通告警夜间电话应为 0，实际 %d", res.KPI.WarningNightCalls)
	}
}

// TestBaselineReproducesIncident 基线必须复现故事中的关键卡点
func TestBaselineReproducesIncident(t *testing.T) {
	ds := data.Build()
	res := Run(ds, ds.BaseConfig)
	stuck := 0
	for _, inc := range res.Incidents {
		if inc.Severity == model.SevCritical && inc.Stuck {
			stuck++
		}
	}
	if stuck == 0 {
		t.Fatal("基线应当至少有 1 条卡住的严重告警")
	}
	findings := ValidateRoster(ds, nil)
	rules := map[string]bool{}
	for _, f := range findings {
		rules[f.Rule] = true
	}
	for _, want := range []string{"inactive_person", "leave_conflict"} {
		if !rules[want] {
			t.Fatalf("排班检查缺少 %s 类问题", want)
		}
	}
}

// TestDeterminism 同种子两次推演结果必须完全一致
func TestDeterminism(t *testing.T) {
	ds := data.Build()
	r1 := Run(ds, data.StrategyConfig(ds.BaseConfig))
	r2 := Run(ds, data.StrategyConfig(ds.BaseConfig))
	if len(r1.Events) != len(r2.Events) {
		t.Fatal("两次推演事件数不同")
	}
	for i := range r1.Events {
		a, b := r1.Events[i], r2.Events[i]
		if !a.At.Equal(b.At) || a.Type != b.Type || a.PersonID != b.PersonID ||
			a.Channel != b.Channel || a.Noticed != b.Noticed || a.Accepted != b.Accepted {
			t.Fatalf("第 %d 个事件不一致：%+v vs %+v", i, a, b)
		}
	}
}

func diff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}
