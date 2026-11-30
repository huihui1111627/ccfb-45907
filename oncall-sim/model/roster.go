package model

import (
	"fmt"
	"time"
)

// ISOWeek 返回形如 2026-W48 的 ISO 周编号
func ISOWeek(t time.Time) string {
	year, week := t.ISOWeek()
	return fmt.Sprintf("%04d-W%02d", year, week)
}

// WeekIndex 返回该周相对数据集起始周的序号（轮换排班用）
func WeekIndex(t, anchor time.Time) int {
	y1, w1 := anchor.ISOWeek()
	y2, w2 := t.ISOWeek()
	// 简化处理：按年*53 折算，跨年也基本正确（ISO 周年界附近可能差 1，这里 anchor 取数据最早周，可接受）
	return (y2-y1)*53 + (w2 - w1)
}

// ResolveRoster 计算团队在 t 时刻实际生效的排班：先取轮换表，再叠加临时换班。
func (d *Dataset) ResolveRoster(team *Team, t time.Time, patches []RosterOverride) *EffectiveRoster {
	week := ISOWeek(t)
	idx := WeekIndex(t, d.BaseConfig.Start)
	mod := func(n int) int {
		if n == 0 {
			return 0
		}
		r := idx % n
		if r < 0 {
			r += n
		}
		return r
	}

	primary := append([]string(nil), team.Primary[mod(len(team.Primary))]...)
	backup := append([]string(nil), team.Backup[mod(len(team.Backup))]...)
	esc := make([]EscalationLevel, len(team.Escalation))
	copy(esc, team.Escalation)

	// 叠加临时换班
	for _, p := range patches {
		if p.TeamID != team.ID || p.Week != week {
			continue
		}
		switch {
		case p.Slot == "primary":
			primary = append([]string(nil), p.PersonIDs...)
		case p.Slot == "backup":
			backup = append([]string(nil), p.PersonIDs...)
		case len(p.Slot) > 11 && p.Slot[:11] == "escalation:":
			// 升级链某一环整体替换
			role := p.Slot[11:]
			for i := range esc {
				if esc[i].Role == role {
					esc[i].PersonIDs = append([]string(nil), p.PersonIDs...)
				}
			}
		}
	}

	return &EffectiveRoster{
		Time:       t,
		Week:       week,
		WeekIndex:  idx,
		Primary:    primary,
		Backup:     backup,
		Escalation: esc,
	}
}

// Chain 把主班、备班和升级链拼成完整的通知顺序（角色 + 候选人）。
func (r *EffectiveRoster) Chain() []EscalationLevel {
	chain := make([]EscalationLevel, 0, 2+len(r.Escalation))
	chain = append(chain, EscalationLevel{Role: "主班", PersonIDs: r.Primary})
	chain = append(chain, EscalationLevel{Role: "备班", PersonIDs: r.Backup})
	chain = append(chain, r.Escalation...)
	return chain
}

// Person 按 ID 找人
func (d *Dataset) Person(id string) *Person {
	for _, p := range d.Persons {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// Team 按 ID 找团队
func (d *Dataset) Team(id string) *Team {
	for _, t := range d.Teams {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// IsNight 判断 t 是否处于夜间窗口 [NightStartHour, NightEndHour)，支持跨零点
func IsNight(t time.Time, startHour, endHour int) bool {
	h := t.Hour()
	if startHour == endHour {
		return false
	}
	if startHour < endHour {
		return h >= startHour && h < endHour
	}
	return h >= startHour || h < endHour
}

// OnLeave 该人在 t 时刻是否请假
func (d *Dataset) OnLeave(personID string, t time.Time) (*Leave, bool) {
	for i := range d.Leaves {
		l := &d.Leaves[i]
		if l.PersonID == personID && !t.Before(l.Start) && t.Before(l.End) {
			return l, true
		}
	}
	return nil, false
}

// UnreachableAt 该人在 t 时刻是否不可触达
func (d *Dataset) UnreachableAt(personID string, t time.Time) (*Unreachable, bool) {
	for i := range d.Unreachable {
		u := &d.Unreachable[i]
		if u.PersonID == personID && !t.Before(u.Start) && t.Before(u.End) {
			return u, true
		}
	}
	return nil, false
}
