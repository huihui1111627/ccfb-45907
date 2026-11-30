package api

import (
	"encoding/json"
	"net/http"
	"time"

	"oncall-sim/model"
	"oncall-sim/sim"
)

// RosterPersonView 排班日历上的一个人
type RosterPersonView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Flag   string `json:"flag"` // ok / danger / warning，前端据此着色
	Note   string `json:"note"` // 请假/调岗等说明
}

// RosterSlotView 一周的主班/备班/升级链
type RosterSlotView struct {
	Week       string             `json:"week"`
	WeekIndex  int                `json:"weekIndex"`
	IsCurrent  bool               `json:"isCurrent"`
	Primary    []RosterPersonView `json:"primary"`
	Backup     []RosterPersonView `json:"backup"`
	Escalation []struct {
		Role    string             `json:"role"`
		Persons []RosterPersonView `json:"persons"`
	} `json:"escalation"`
}

// RosterTeamView 一个团队完整 4 周日历
type RosterTeamView struct {
	TeamID string           `json:"teamId"`
	Name   string           `json:"name"`
	Weeks  []RosterSlotView `json:"weeks"`
}

func (s *Server) handleRoster(w http.ResponseWriter, r *http.Request) {
	var req SimRequest
	if r.Body != nil && r.ContentLength != 0 {
		_ = decodeBody(r, &req)
	}
	cfg := s.resolveConfig(req)

	probe := s.ds.BaseConfig.Start.Add(2 * time.Hour)
	currentWeek := model.ISOWeek(probe)

	var out []RosterTeamView
	for _, team := range s.ds.Teams {
		tv := RosterTeamView{TeamID: team.ID, Name: team.Name}
		for wi := 0; wi < 4; wi++ {
			t := sim.WeekNTime(s.ds.BaseConfig.Start, wi)
			roster := s.ds.ResolveRoster(team, t, cfg.RosterPatches)
			slot := RosterSlotView{
				Week: roster.Week, WeekIndex: wi, IsCurrent: roster.Week == currentWeek,
				Primary: s.personViews(roster.Primary, t),
				Backup:  s.personViews(roster.Backup, t),
			}
			for _, lvl := range roster.Escalation {
				slot.Escalation = append(slot.Escalation, struct {
					Role    string             `json:"role"`
					Persons []RosterPersonView `json:"persons"`
				}{Role: lvl.Role, Persons: s.personViews(lvl.PersonIDs, t)})
			}
			tv.Weeks = append(tv.Weeks, slot)
		}
		out = append(out, tv)
	}
	writeJSON(w, out)
}

func (s *Server) personViews(ids []string, at time.Time) []RosterPersonView {
	if len(ids) == 0 {
		return []RosterPersonView{{ID: "-", Name: "空班", Status: "empty", Flag: "danger", Note: "该班次无人值守"}}
	}
	out := make([]RosterPersonView, 0, len(ids))
	for _, id := range ids {
		p := s.ds.Person(id)
		if p == nil {
			out = append(out, RosterPersonView{ID: id, Name: id, Status: "missing", Flag: "danger", Note: "人员不存在"})
			continue
		}
		v := RosterPersonView{ID: p.ID, Name: p.Name, Status: string(p.Status), Flag: "ok"}
		switch p.Status {
		case model.StatusResigned:
			v.Flag, v.Note = "danger", "已离职"
		case model.StatusTransferred:
			v.Flag, v.Note = "danger", "已调岗"
		}
		if l, ok := s.ds.OnLeave(id, at); ok {
			v.Flag = "danger"
			v.Note = "请假：" + l.Reason
		}
		if u, ok := s.ds.UnreachableAt(id, at); ok {
			if v.Flag == "ok" {
				v.Flag = "warning"
			}
			v.Note = "不可触达：" + u.Reason
		}
		out = append(out, v)
	}
	return out
}

func decodeBody(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(v)
}
