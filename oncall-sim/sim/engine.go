package sim

import (
	"fmt"
	"strings"
	"time"

	"oncall-sim/model"
)

// incidentState 推演过程中一个事件的内部状态
type incidentState struct {
	id          string
	teamID      string
	severity    model.Severity
	title       string
	firstAt     time.Time
	alertIDs    []string
	open        bool
	acked       bool
	ackedAt     time.Time
	ackBy       string
	ackChannel  model.Channel
	ackHop      int
	ackRole     string
	recoveredAt time.Time
	hop         int
	chIdx       int // 顺序模式下当前环已用到的渠道序号
	chain       []model.EscalationLevel
	hopStart    time.Time // 当前环开始时间
	lastHopEnd  time.Time // 上一环结束（升级）时间，用于升级宽限判定
	timeoutGen  int64     // 超时代数：每次重排 +1，旧超时事件靠它失效
}

// Engine 离散事件模拟引擎
type Engine struct {
	ds  *model.Dataset
	cfg model.SimConfig
	kr  *keyedRand
	q   *eventQueue

	incidents map[string]*incidentState
	// 合并用：key -> 仍处于合并窗口内的事件
	mergeOpen map[string]*incidentState
	// 限流用：source 前缀 -> 最近一小时放行时间
	rateWindow map[string][]time.Time
	// 原始告警 ID -> 事件 ID（恢复类告警查找用）
	alertToIncident map[string]string

	events     []*Event
	suppressed []*Event
	wakeByPid  map[string]int
	callByPid  map[string]int
}

// Run 执行一次完整推演
func Run(ds *model.Dataset, cfg model.SimConfig) *SimResult {
	e := &Engine{
		ds:              ds,
		cfg:             cfg,
		kr:              newKeyedRand(cfg.Seed),
		q:               newEventQueue(),
		incidents:       map[string]*incidentState{},
		mergeOpen:       map[string]*incidentState{},
		rateWindow:      map[string][]time.Time{},
		alertToIncident: map[string]string{},
		wakeByPid:       map[string]int{},
		callByPid:       map[string]int{},
	}
	e.scheduleAlerts()
	e.q.push(&Event{At: cfg.End, Type: EvSimEnd})
	e.loop()
	return e.buildResult()
}

func (e *Engine) scheduleAlerts() {
	for _, a := range e.ds.Alerts {
		if a.FiredAt.Before(e.cfg.Start) || !a.FiredAt.Before(e.cfg.End) {
			continue
		}
		e.q.push(&Event{
			At:         a.FiredAt,
			Type:       EvAlert,
			AlertID:    a.ID,
			TeamID:     a.TeamID,
			IncidentID: "-",
			Detail:     a.Title,
		})
	}
}

func (e *Engine) loop() {
	for {
		ev := e.q.pop()
		if ev == nil {
			return
		}
		// 收口事件之后不再处理业务事件
		if ev.Type == EvSimEnd {
			e.finalizeAll(ev.At)
			return
		}
		e.events = append(e.events, ev)
		switch ev.Type {
		case EvAlert:
			e.handleAlert(ev)
		case EvSend:
			e.handleSend(ev)
		case EvTimeout:
			e.handleTimeout(ev)
		case EvAck:
			e.handleAck(ev)
		}
	}
}

// ---------------- 告警预处理：抑制、限流、合并、恢复 ----------------

func (e *Engine) handleAlert(ev *Event) {
	a := e.alertByID(ev.AlertID)
	if a == nil {
		return
	}

	// 恢复类告警：关闭对应事件
	if a.Kind == "recovery" {
		ev.Detail = a.Title
		incID, ok := e.alertToIncident[a.RecoversID]
		if !ok {
			ev.Detail = "恢复告警找不到对应事件：" + a.Title
			return
		}
		inc := e.incidents[incID]
		if inc != nil && inc.open {
			inc.open = false
			inc.recoveredAt = a.FiredAt
			inc.timeoutGen++ // 作废待处理的环超时
			e.q.push(&Event{
				At: a.FiredAt, Type: EvRecover, IncidentID: inc.id,
				TeamID: inc.teamID, AlertID: a.ID, Detail: a.Title,
			})
		}
		return
	}

	// 1) 规则抑制
	if e.cfg.SuppressionEnabled && e.isSuppressed(a) {
		ev.Suppressed = true
		ev.Detail = "规则抑制：" + a.Title
		e.suppressed = append(e.suppressed, ev)
		return
	}

	// 2) 吵闹源限流
	if e.cfg.NoisyRatePerHour > 0 && e.rateLimited(a) {
		ev.Suppressed = true
		ev.Detail = fmt.Sprintf("吵闹源限流（>%d 条/小时）：%s", e.cfg.NoisyRatePerHour, a.Title)
		e.suppressed = append(e.suppressed, ev)
		return
	}

	// 3) 同源同级合并（窗口内）
	key := mergeKey(a)
	if e.cfg.MergeWindowM > 0 {
		if parent := e.lookupMergeParent(key, a.FiredAt); parent != nil {
			parent.alertIDs = append(parent.alertIDs, a.ID)
			e.alertToIncident[a.ID] = parent.id
			ev.Merged = true
			ev.MergedInto = parent.id
			ev.IncidentID = parent.id
			ev.Detail = "合并进 " + parent.id + "：" + a.Title
			return
		}
	}

	// 4) 新事件
	inc := e.newIncident(a, key)
	ev.IncidentID = inc.id
	ev.Detail = "新事件：" + a.Title
	e.enterHop(inc, a.FiredAt)
}

func (e *Engine) lookupMergeParent(key string, at time.Time) *incidentState {
	parent, ok := e.mergeOpen[key]
	if !ok {
		return nil
	}
	windowEnd := parent.firstAt.Add(mins(e.cfg.MergeWindowM))
	// 事件已确认不等于已恢复：确认后窗口内的同源告警仍合并进同一故障，
	// 避免“一个故障、多条工单”。只有恢复或窗口过期才关闭合并入口。
	if !at.Before(windowEnd) || (!parent.recoveredAt.IsZero()) {
		delete(e.mergeOpen, key)
		return nil
	}
	return parent
}

func (e *Engine) newIncident(a *model.Alert, key string) *incidentState {
	team := e.ds.Team(a.TeamID)
	roster := e.ds.ResolveRoster(team, a.FiredAt, e.cfg.RosterPatches)
	inc := &incidentState{
		id:       fmt.Sprintf("INC-%s-%s", a.TeamID, strings.ToUpper(shortHash(key+a.ID))),
		teamID:   a.TeamID,
		severity: a.Severity,
		title:    a.Title,
		firstAt:  a.FiredAt,
		alertIDs: []string{a.ID},
		open:     true,
		chain:    roster.Chain(),
	}
	e.incidents[inc.id] = inc
	e.alertToIncident[a.ID] = inc.id
	e.mergeOpen[key] = inc
	return inc
}

func (e *Engine) isSuppressed(a *model.Alert) bool {
	for _, r := range e.cfg.SuppressionRules {
		sevMatch := false
		for _, s := range r.Severity {
			if s == string(a.Severity) {
				sevMatch = true
				break
			}
		}
		if !sevMatch {
			continue
		}
		if r.Source == "*" || strings.HasPrefix(a.Source, r.Source) {
			return true
		}
	}
	return false
}

func (e *Engine) rateLimited(a *model.Alert) bool {
	src := sourcePrefix(a.Source)
	noisy := map[string]bool{"gwlogs": true, "k8s-watch": true, "job-scheduler": true}
	if !noisy[src] {
		return false
	}
	cutoff := a.FiredAt.Add(-time.Hour)
	kept := e.rateWindow[src][:0]
	for _, t := range e.rateWindow[src] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= e.cfg.NoisyRatePerHour {
		e.rateWindow[src] = kept
		return true
	}
	kept = append(kept, a.FiredAt)
	e.rateWindow[src] = kept
	return false
}

// mergeKey 同团队 + 同级别的告警在窗口内归一为一个事件。
// 真实故障往往由多个监控源同时报出（探针、接口、回调），按团队+级别合并才能还原“一个故障”。
func mergeKey(a *model.Alert) string {
	return a.TeamID + "|" + string(a.Severity)
}

// sourcePrefix 去掉来源尾部的实例编号：gwlogs-1 -> gwlogs，k8s-watch-pod -> k8s-watch
func sourcePrefix(s string) string {
	for _, p := range []string{"k8s-watch"} {
		if strings.HasPrefix(s, p) {
			return p
		}
	}
	if i := strings.IndexByte(s, '-'); i > 0 {
		return s[:i]
	}
	return s
}

// ---------------- 升级与通知 ----------------

func (e *Engine) rule(sev model.Severity) *model.SeverityRule {
	if r, ok := e.cfg.SeverityRules[sev]; ok {
		return r
	}
	return &model.SeverityRule{
		Channels: []model.Channel{model.ChMessage}, ChannelTimeoutM: 15,
		Hops: []string{"*"}, HopTimeoutM: 30, NightCall: false,
	}
}

// hopAllowed 角色是否在该级别配置的升级链上
func (e *Engine) hopAllowed(rule *model.SeverityRule, role string) bool {
	for _, h := range rule.Hops {
		if h == "*" || h == role {
			return true
		}
	}
	return false
}

// hopDeadline 当前环的固定截止时间 = 环开始 + HopTimeoutM
func (e *Engine) hopDeadline(inc *incidentState) time.Time {
	return inc.hopStart.Add(mins(e.rule(inc.severity).HopTimeoutM))
}

// enterHop 进入升级链的下一环：跳过未配置角色，安排渠道通知，并挂一个环超时。
// 每环只有一个超时事件，渠道切换不改变环截止时间，避免残留作废超时。
func (e *Engine) enterHop(inc *incidentState, at time.Time) {
	rule := e.rule(inc.severity)
	for inc.hop < len(inc.chain) && !e.hopAllowed(rule, inc.chain[inc.hop].Role) {
		inc.hop++
	}
	if inc.hop >= len(inc.chain) {
		// 升级链走完仍无人确认：事件挂起，等恢复或推演收口
		return
	}
	inc.hopStart = at
	inc.chIdx = 0
	level := inc.chain[inc.hop]
	night := model.IsNight(at, e.cfg.NightStartHour, e.cfg.NightEndHour)

	if rule.ParallelChannels {
		// 并行：同刻发出所有可用渠道，统一等环超时
		var usable []model.Channel
		for _, ch := range rule.Channels {
			if ch == model.ChCall && !rule.NightCall && night {
				e.recordSkip(inc, at, ch, level, "夜间策略：该级别不拨打电话")
				continue
			}
			usable = append(usable, ch)
		}
		if len(usable) == 0 {
			e.advanceHop(inc, at)
			return
		}
		for _, ch := range usable {
			e.q.push(&Event{
				At: at, Type: EvSend, IncidentID: inc.id, TeamID: inc.teamID,
				Hop: inc.hop, Role: level.Role, Channel: ch, Night: night,
			})
		}
	} else {
		// 顺序：先发第一个可用渠道
		ch, ok := e.nextAllowedChannel(inc, night)
		if !ok {
			e.advanceHop(inc, at)
			return
		}
		e.q.push(&Event{
			At: at, Type: EvSend, IncidentID: inc.id, TeamID: inc.teamID,
			Hop: inc.hop, Role: level.Role, Channel: ch, Night: night,
		})
	}
	e.scheduleHopTimeout(inc, e.hopDeadline(inc))
}

// nextAllowedChannel 返回顺序模式下 chIdx 起第一个夜间允许的渠道
func (e *Engine) nextAllowedChannel(inc *incidentState, night bool) (model.Channel, bool) {
	rule := e.rule(inc.severity)
	for inc.chIdx < len(rule.Channels) {
		ch := rule.Channels[inc.chIdx]
		if ch == model.ChCall && !rule.NightCall && night {
			e.recordSkip(inc, inc.hopStart, ch, inc.chain[inc.hop], "夜间策略：该级别不拨打电话")
			inc.chIdx++
			continue
		}
		inc.chIdx++
		return ch, true
	}
	return "", false
}

// advanceHop 当前环耗尽，进入下一环。代数由新环的 scheduleHopTimeout 推进，
// 因此上一环残留的超时事件触发时 Gen 必然不匹配，会被自动丢弃。
func (e *Engine) advanceHop(inc *incidentState, at time.Time) {
	inc.lastHopEnd = at
	inc.hop++
	e.enterHop(inc, at)
}

func (e *Engine) recordSkip(inc *incidentState, at time.Time, ch model.Channel, level model.EscalationLevel, detail string) {
	e.q.push(&Event{
		At: at, Type: EvSend, IncidentID: inc.id, TeamID: inc.teamID,
		Hop: inc.hop, Role: level.Role, Channel: ch,
		Delivered: false, Noticed: false, Detail: detail,
		PersonName: strings.Join(e.namesOf(level.PersonIDs), "/"),
	})
}

func (e *Engine) handleSend(ev *Event) {
	inc := e.incidents[ev.IncidentID]
	if inc == nil || !inc.open || inc.acked || ev.Hop != inc.hop {
		return
	}
	level := inc.chain[ev.Hop]
	night := model.IsNight(ev.At, e.cfg.NightStartHour, e.cfg.NightEndHour)
	ev.Night = night

	person, failReason := e.pickPerson(level, ev.At)
	if person == nil {
		ev.Delivered = false
		ev.PersonName = strings.Join(e.namesOf(level.PersonIDs), "/")
		ev.Detail = failReason
		// 无法送达：并行模式等环超时统一升级；顺序模式立刻尝试下一渠道
		if !e.rule(inc.severity).ParallelChannels {
			e.tryNextChannel(inc, ev.At, night)
		}
		return
	}

	ev.PersonID = person.ID
	ev.PersonName = person.Name
	ev.Delivered = true

	beh := behaviorFor(person, ev.Channel)
	prob := beh.ProbDay
	if night {
		prob = beh.ProbNight
	}
	noticed := e.kr.roll(prob, inc.id, person.ID, string(ev.Channel), ev.Hop, "notice")
	ev.Noticed = noticed
	if ev.Channel == model.ChCall && night {
		e.callByPid[person.ID]++
	}
	if night && ev.Channel == model.ChCall && noticed {
		ev.WakesUp = true
		e.wakeByPid[person.ID]++
	}

	if !noticed {
		ev.Detail = fmt.Sprintf("%s已送达，未被注意到（注意概率 %.0f%%）", ev.Channel.Label(), prob*100)
		// 并行模式等环超时；顺序模式等到本渠道超时再换渠道（见 handleTimeout）
		return
	}

	latency := e.kr.latency(beh.LatMin, beh.LatMax, inc.id, person.ID, string(ev.Channel), ev.Hop, "latency")
	ev.Detail = fmt.Sprintf("%s已送达并被注意到，响应耗时 %.1f 分钟", ev.Channel.Label(), latency)
	e.q.push(&Event{
		At: ev.At.Add(mins(latency)), Type: EvAck, IncidentID: inc.id, TeamID: inc.teamID,
		Hop: ev.Hop, Role: level.Role, PersonID: person.ID, PersonName: person.Name,
		Channel: ev.Channel, AlertID: inc.alertIDs[0],
	})
}

// tryNextChannel 顺序模式：本渠道失败后，立刻在同一环内尝试下一渠道；
// 渠道耗尽则升级。环截止时间保持不变。
func (e *Engine) tryNextChannel(inc *incidentState, at time.Time, night bool) {
	ch, ok := e.nextAllowedChannel(inc, night)
	if !ok {
		e.advanceHop(inc, at)
		return
	}
	e.q.push(&Event{
		At: at, Type: EvSend, IncidentID: inc.id, TeamID: inc.teamID,
		Hop: inc.hop, Role: inc.chain[inc.hop].Role, Channel: ch, Night: night,
	})
}

// pickPerson 从一环的候选人里挑一个可送达的人；全部不可达时返回原因
func (e *Engine) pickPerson(level model.EscalationLevel, at time.Time) (*model.Person, string) {
	if len(level.PersonIDs) == 0 {
		return nil, "该班次无人值守（空班）"
	}
	var lastReason string
	for _, pid := range level.PersonIDs {
		p := e.ds.Person(pid)
		if p == nil {
			lastReason = "排班引用了不存在的人员 " + pid
			continue
		}
		switch p.Status {
		case model.StatusTransferred:
			lastReason = p.Name + " 已调岗，联系方式失效"
			continue
		case model.StatusResigned:
			lastReason = p.Name + " 已离职，联系方式失效"
			continue
		}
		if _, onLeave := e.ds.OnLeave(p.ID, at); onLeave {
			lastReason = p.Name + " 请假中，未安排代班"
			continue
		}
		if u, unreachable := e.ds.UnreachableAt(p.ID, at); unreachable {
			lastReason = p.Name + " 不可触达（" + u.Reason + "）"
			continue
		}
		return p, ""
	}
	return nil, lastReason
}

// handleTimeout 环超时：顺序模式下若还有渠道没试且没到环截止，先换渠道；否则升级。
func (e *Engine) handleTimeout(ev *Event) {
	inc := e.incidents[ev.IncidentID]
	if inc == nil || !inc.open || inc.acked {
		ev.Detail = "超时触发时事件已关闭，丢弃"
		return
	}
	if ev.Gen != inc.timeoutGen {
		ev.Detail = "已被后续动作作废的旧超时，丢弃"
		return
	}
	rule := e.rule(inc.severity)
	night := model.IsNight(ev.At, e.cfg.NightStartHour, e.cfg.NightEndHour)

	if !rule.ParallelChannels && inc.chIdx < len(rule.Channels) {
		// 单渠道超时，但环时间没花完：换下一个渠道，重排一个取两者较早的超时
		ch, ok := e.nextAllowedChannel(inc, night)
		if ok {
			ev.Detail = "本渠道等待确认超时，切换到" + ch.Label()
			sendAt := ev.At
			e.q.push(&Event{
				At: sendAt, Type: EvSend, IncidentID: inc.id, TeamID: inc.teamID,
				Hop: inc.hop, Role: inc.chain[inc.hop].Role, Channel: ch, Night: night,
			})
			channelDeadline := sendAt.Add(mins(rule.ChannelTimeoutM))
			hopDeadline := e.hopDeadline(inc)
			next := channelDeadline
			if hopDeadline.Before(next) {
				next = hopDeadline
			}
			e.scheduleHopTimeout(inc, next)
			return
		}
	}
	ev.Detail = "本环节等待确认超时，升级到下一环"
	e.advanceHop(inc, ev.At)
}

func (e *Engine) handleAck(ev *Event) {
	inc := e.incidents[ev.IncidentID]
	if inc == nil || !inc.open || inc.acked {
		ev.Detail = ev.PersonName + " 的确认到达时事件已关闭，忽略"
		return
	}
	// 升级宽限：刚从上一环升级出来不久，上一环人员的确认仍然算数，
	// 避免“人已经在处理、确认只晚了几十秒却被丢弃”
	rule := e.rule(inc.severity)
	if ev.Hop != inc.hop {
		grace := rule.AckGraceM
		if grace > 0 && ev.Hop == inc.hop-1 && !inc.lastHopEnd.IsZero() &&
			!ev.At.After(inc.lastHopEnd.Add(mins(grace))) {
			ev.Accepted = true
			inc.acked = true
			inc.open = false
			inc.ackedAt = ev.At
			inc.ackBy = ev.PersonID
			inc.ackChannel = ev.Channel
			inc.ackHop = ev.Hop
			inc.ackRole = ev.Role
			inc.timeoutGen++
			ev.Detail = ev.PersonName + " 在升级宽限期内通过" + ev.Channel.Label() + "确认事件"
			return
		}
		ev.Detail = ev.PersonName + " 的确认晚于升级动作，忽略"
		return
	}
	ev.Accepted = true
	inc.acked = true
	inc.open = false
	inc.ackedAt = ev.At
	inc.ackBy = ev.PersonID
	inc.ackChannel = ev.Channel
	inc.ackHop = ev.Hop
	inc.ackRole = ev.Role
	inc.timeoutGen++ // 作废环超时
	ev.Detail = ev.PersonName + " 通过" + ev.Channel.Label() + "确认事件"
}

func (e *Engine) scheduleHopTimeout(inc *incidentState, at time.Time) {
	inc.timeoutGen++
	e.q.push(&Event{
		At: at, Type: EvTimeout, IncidentID: inc.id, TeamID: inc.teamID,
		Hop: inc.hop, Gen: inc.timeoutGen,
	})
}

// finalizeAll 推演收口：仍开着的事件标记为未确认
func (e *Engine) finalizeAll(at time.Time) {
	for _, inc := range e.incidents {
		if inc.open && !inc.acked {
			inc.open = false
			e.events = append(e.events, &Event{
				At: at, Type: EvSimEnd, IncidentID: inc.id, TeamID: inc.teamID,
				Detail: "推演结束仍未确认，事件挂起",
			})
		}
	}
}

func (e *Engine) alertByID(id string) *model.Alert {
	for _, a := range e.ds.Alerts {
		if a.ID == id {
			return a
		}
	}
	return nil
}

func (e *Engine) namesOf(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if p := e.ds.Person(id); p != nil {
			out = append(out, p.Name)
		} else {
			out = append(out, id)
		}
	}
	return out
}

func behaviorFor(p *model.Person, ch model.Channel) model.ChannelBehavior {
	switch ch {
	case model.ChSMS:
		return p.Behaviors.SMS
	case model.ChCall:
		return p.Behaviors.Call
	}
	return p.Behaviors.Message
}

func mins(m float64) time.Duration {
	return time.Duration(m * float64(time.Minute))
}
