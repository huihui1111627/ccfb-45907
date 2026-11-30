package sim

import (
	"fmt"
	"sort"

	"oncall-sim/model"
)

// buildResult 从事件表回放每个事件的时间线、通知与升级环节，并汇总 KPI。
// 页面上的确认时间、升级位置、叫醒次数全部来自这里，与逐事件模拟严格一致。
func (e *Engine) buildResult() *SimResult {
	res := &SimResult{
		ConfigName: e.cfg.Name,
		Start:      e.cfg.Start,
		End:        e.cfg.End,
		Suppressed: append([]*Event(nil), e.suppressed...),
		Events:     append([]*Event(nil), e.events...),
	}

	// 事件按首条告警时间稳定排序
	ids := make([]string, 0, len(e.incidents))
	for id := range e.incidents {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		return e.incidents[ids[i]].firstAt.Before(e.incidents[ids[j]].firstAt)
	})

	var critConfirm []float64
	for _, id := range ids {
		inc := e.incidents[id]
		r := e.buildIncident(inc)
		res.Incidents = append(res.Incidents, *r)
		if inc.severity == model.SevCritical {
			res.KPI.CriticalTotal++ // 按事件计数：合并进来的同源告警不重复算
			if inc.acked {
				res.KPI.CriticalAcked++
				if r.ConfirmMin != nil {
					critConfirm = append(critConfirm, *r.ConfirmMin)
					if *r.ConfirmMin <= 5 {
						res.KPI.CriticalWithin5++
					}
				}
			} else {
				res.KPI.CriticalStuck++
			}
		}
	}
	if len(critConfirm) > 0 {
		var sum, mx float64
		for _, v := range critConfirm {
			sum += v
			if v > mx {
				mx = v
			}
		}
		res.KPI.CriticalAvgConfirm = round2(sum / float64(len(critConfirm)))
		res.KPI.CriticalMaxConfirm = round2(mx)
	}

	// 全局计数
	res.KPI.AlertsTotal = len(e.ds.Alerts)
	res.KPI.SuppressedCount = len(e.suppressed)
	merged := 0
	for _, ev := range e.events {
		if ev.Merged {
			merged++
		}
	}
	res.KPI.MergedCount = merged
	res.KPI.IncidentsTotal = len(e.incidents)
	var wakeTotal, notifTotal, warnNightCalls int
	for _, n := range e.wakeByPid {
		wakeTotal += n
	}
	for _, ev := range e.events {
		if ev.Type == EvSend {
			notifTotal++
		}
		if ev.Type == EvSend && ev.Channel == model.ChCall && ev.Night {
			inc := e.incidents[ev.IncidentID]
			if inc != nil && inc.severity == model.SevWarning {
				warnNightCalls++
			}
		}
	}
	res.KPI.TotalWakeCalls = wakeTotal
	res.KPI.Notifications = notifTotal
	res.KPI.WarningNightCalls = warnNightCalls

	res.WakeStats = e.buildWakeStats()
	return res
}

func (e *Engine) buildIncident(inc *incidentState) *IncidentResult {
	team := e.ds.Team(inc.teamID)
	r := &IncidentResult{
		ID:         inc.id,
		TeamID:     inc.teamID,
		TeamName:   team.Name,
		Severity:   inc.severity,
		Title:      inc.title,
		FirstAt:    inc.firstAt,
		AlertIDs:   append([]string(nil), inc.alertIDs...),
		AlertCount: len(inc.alertIDs),
	}

	// 时间线：与该事件相关的全部事件（含 alert/send/timeout/ack/recover/sim_end）
	timeline := make([]*Event, 0)
	for _, ev := range e.events {
		if ev.IncidentID == inc.id {
			timeline = append(timeline, ev)
		}
	}
	r.Timeline = timeline

	// 通知明细 + 按环聚合
	hopMap := map[int]*HopTrace{}
	var hopOrder []int
	getHop := func(hop int, role string) *HopTrace {
		if h, ok := hopMap[hop]; ok {
			return h
		}
		var pids, names []string
		if hop < len(inc.chain) {
			pids = append(pids, inc.chain[hop].PersonIDs...)
			names = e.namesOf(inc.chain[hop].PersonIDs)
		}
		h := &HopTrace{Hop: hop, Role: role, PersonIDs: pids, PersonNames: names}
		hopMap[hop] = h
		hopOrder = append(hopOrder, hop)
		return h
	}

	for _, ev := range timeline {
		if ev.Type != EvSend {
			continue
		}
		h := getHop(ev.Hop, ev.Role)
		if h.StartedAt.IsZero() || ev.At.Before(h.StartedAt) {
			h.StartedAt = ev.At
		}
		if h.EndedAt.IsZero() || ev.At.After(h.EndedAt) {
			h.EndedAt = ev.At
		}
		ct := ChannelTrace{
			At: ev.At, Channel: ev.Channel, PersonID: ev.PersonID,
			PersonName: ev.PersonName, Role: ev.Role, Hop: ev.Hop,
			Delivered: ev.Delivered, Noticed: ev.Noticed, WakesUp: ev.WakesUp,
			Night: ev.Night, Detail: ev.Detail,
		}
		h.Notifications = append(h.Notifications, ct)
		r.Notifications = append(r.Notifications, ct)
	}
	for _, ev := range timeline {
		if ev.Type == EvTimeout {
			if h, ok := hopMap[ev.Hop]; ok {
				h.Status = "timeout"
				h.Detail = ev.Detail
				h.EndedAt = ev.At
			}
		}
	}
	sort.Ints(hopOrder)
	for _, hop := range hopOrder {
		h := hopMap[hop]
		if h.Status == "" {
			switch {
			case hasUndelivered(h):
				h.Status = "failed"
			case hasUnnoticed(h):
				h.Status = "timeout"
			default:
				h.Status = "ok"
			}
		}
		r.Hops = append(r.Hops, *h)
	}

	// 状态与确认时间（直接取模拟状态，不做二次推算）
	switch {
	case inc.acked:
		r.Status = "acked"
		r.AckedAt = &inc.ackedAt
		r.AckBy = inc.ackBy
		if p := e.ds.Person(inc.ackBy); p != nil {
			r.AckByName = p.Name
		}
		r.AckHop = inc.ackHop
		r.AckRole = inc.ackRole
		r.AckChannel = inc.ackChannel
		d := inc.ackedAt.Sub(inc.firstAt).Minutes()
		r.ConfirmMin = &d
	case !inc.recoveredAt.IsZero():
		r.Status = "auto_resolved"
		rc := inc.recoveredAt
		r.RecoveredAt = &rc
	default:
		r.Status = "unacked"
	}

	// 卡住判定：未确认且升级链已走完（或最后一环全员不可达）
	if r.Status == "unacked" {
		r.Stuck = true
		lastHop := inc.hop
		if lastHop >= len(inc.chain) {
			lastHop = len(inc.chain) - 1
		}
		r.StuckHop = lastHop
		if lastHop >= 0 && lastHop < len(inc.chain) {
			r.StuckRole = inc.chain[lastHop].Role
		}
		r.StuckAt = &e.cfg.End
		r.StuckDetail = e.stuckReason(inc, lastHop)
	}
	return r
}

func (e *Engine) stuckReason(inc *incidentState, hop int) string {
	// 从时间线的 send 事件里找不可达原因，同时记录最后一次送达情况
	var reason string
	var lastSend *Event
	for _, ev := range e.events {
		if ev.IncidentID == inc.id && ev.Type == EvSend {
			lastSend = ev
			if !ev.Delivered {
				reason = ev.Detail
			}
		}
	}
	if reason != "" {
		return reason
	}
	if hop < 0 {
		return "升级链为空，无人可通知"
	}
	role := inc.chain[hop].Role
	if lastSend != nil && lastSend.Delivered && !lastSend.Noticed {
		return fmt.Sprintf("升级链走到最后一环「%s」，%s 的%s无人注意到，全链均未确认",
			role, lastSend.PersonName, lastSend.Channel.Label())
	}
	return "升级链走完仍无人确认（最后一环：" + role + "）"
}

func hasUndelivered(h *HopTrace) bool {
	for _, n := range h.Notifications {
		if !n.Delivered {
			return true
		}
	}
	return false
}

func hasUnnoticed(h *HopTrace) bool {
	for _, n := range h.Notifications {
		if n.Delivered && !n.Noticed {
			return true
		}
	}
	return false
}

func (e *Engine) buildWakeStats() []WakeStat {
	// 有夜间电话的人都列出（含被叫醒 0 次的）
	ids := map[string]bool{}
	for pid := range e.wakeByPid {
		ids[pid] = true
	}
	for pid := range e.callByPid {
		ids[pid] = true
	}
	out := make([]WakeStat, 0, len(ids))
	for pid := range ids {
		p := e.ds.Person(pid)
		name, teamName := pid, "跨团队"
		if p != nil {
			name = p.Name
			if t := e.ds.Team(p.TeamID); t != nil {
				teamName = t.Name
			}
		}
		out = append(out, WakeStat{
			PersonID: pid, PersonName: name, TeamName: teamName,
			WakeCalls: e.wakeByPid[pid], AllCalls: e.callByPid[pid],
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].WakeCalls != out[j].WakeCalls {
			return out[i].WakeCalls > out[j].WakeCalls
		}
		return out[i].AllCalls > out[j].AllCalls
	})
	return out
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}
