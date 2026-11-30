package sim

import (
	"fmt"
	"sort"
	"time"

	"oncall-sim/model"
)

type FindingLevel string

const (
	FindingError   FindingLevel = "error"
	FindingWarning FindingLevel = "warning"
)

// Finding 一条排班/升级链检查结果
type Finding struct {
	Level      FindingLevel `json:"level"`
	TeamID     string       `json:"teamId"`
	TeamName   string       `json:"teamName"`
	Week       string       `json:"week"`
	Slot       string       `json:"slot"`
	PersonID   string       `json:"personId"`
	PersonName string       `json:"personName"`
	Rule       string       `json:"rule"`
	Detail     string       `json:"detail"`
}

// ValidateRoster 对推演窗口内每天的实际排班做检查。
// patches 与推演用的临时换班保持一致，保证“检查的就是实际生效的排班”。
func ValidateRoster(ds *model.Dataset, patches []model.RosterOverride) []Finding {
	probe := ds.BaseConfig.Start.Add(2 * time.Hour) // 窗口内取一个确定时刻
	var findings []Finding

	personSeen := map[string]bool{}
	for _, team := range ds.Teams {
		roster := ds.ResolveRoster(team, probe, patches)

		// 1) 空班
		if len(roster.Primary) == 0 {
			findings = append(findings, Finding{
				Level: FindingError, TeamID: team.ID, TeamName: team.Name,
				Week: roster.Week, Slot: "primary",
				Rule: "empty_slot", Detail: fmt.Sprintf("%s 当周主班为空班", roster.Week),
			})
		}
		if len(roster.Backup) == 0 {
			findings = append(findings, Finding{
				Level: FindingError, TeamID: team.ID, TeamName: team.Name,
				Week: roster.Week, Slot: "backup",
				Rule: "empty_slot", Detail: fmt.Sprintf("%s 当周备班为空班", roster.Week),
			})
		}

		// 2) 主班/备班人员：离职、调岗、请假
		checkSlot := func(slot string, pids []string) {
			for _, pid := range pids {
				personSeen[pid] = true
				p := ds.Person(pid)
				if p == nil {
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: slot, PersonID: pid, PersonName: pid,
						Rule: "missing_person", Detail: "排班引用了不存在的人员 " + pid,
					})
					continue
				}
				switch p.Status {
				case model.StatusResigned:
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: slot, PersonID: pid, PersonName: p.Name,
						Rule: "inactive_person", Detail: p.Name + " 已离职，但仍排在" + slotLabel(slot),
					})
				case model.StatusTransferred:
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: slot, PersonID: pid, PersonName: p.Name,
						Rule: "inactive_person", Detail: p.Name + " 已调岗，但仍排在" + slotLabel(slot),
					})
				}
				if l, onLeave := ds.OnLeave(pid, probe); onLeave {
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: slot, PersonID: pid, PersonName: p.Name,
						Rule: "leave_conflict", Detail: fmt.Sprintf("%s 请假中（%s，%s 至 %s），仍排在%s",
							p.Name, l.Reason, l.Start.Format("01-02 15:04"), l.End.Format("01-02 15:04"), slotLabel(slot)),
					})
				}
				if u, ur := ds.UnreachableAt(pid, probe); ur {
					findings = append(findings, Finding{
						Level: FindingWarning, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: slot, PersonID: pid, PersonName: p.Name,
						Rule: "unreachable_window", Detail: p.Name + " 在窗口内不可触达：" + u.Reason,
					})
				}
			}
		}
		checkSlot("primary", roster.Primary)
		checkSlot("backup", roster.Backup)

		// 3) 升级链上的离职/调岗/请假
		for _, lvl := range roster.Escalation {
			for _, pid := range lvl.PersonIDs {
				p := ds.Person(pid)
				if p == nil {
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: "escalation:" + lvl.Role, PersonID: pid, PersonName: pid,
						Rule: "missing_person", Detail: "升级链「" + lvl.Role + "」引用了不存在的人员 " + pid,
					})
					continue
				}
				switch p.Status {
				case model.StatusResigned:
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: "escalation:" + lvl.Role, PersonID: pid, PersonName: p.Name,
						Rule: "inactive_person", Detail: p.Name + " 已离职，但仍在升级链「" + lvl.Role + "」上",
					})
				case model.StatusTransferred:
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: "escalation:" + lvl.Role, PersonID: pid, PersonName: p.Name,
						Rule: "inactive_person", Detail: p.Name + " 已调岗，但仍在升级链「" + lvl.Role + "」上",
					})
				}
				if l, onLeave := ds.OnLeave(pid, probe); onLeave {
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: "escalation:" + lvl.Role, PersonID: pid, PersonName: p.Name,
						Rule: "leave_conflict", Detail: fmt.Sprintf("%s 请假中（%s），但在升级链「%s」上", p.Name, l.Reason, lvl.Role),
					})
				}
			}
		}
	}

	// 4) 轮换表里其他周的同类问题（覆盖整月，而不只是当周）
	for _, team := range ds.Teams {
		for wi := range team.Primary {
			weekTime := WeekNTime(ds.BaseConfig.Start, wi)
			roster := ds.ResolveRoster(team, weekTime, patches)
			checkEmpty := func(slot string, pids []string) {
				if wi == 0 {
					return // 当周空班已在前面的检查里报过
				}
				if len(pids) == 0 {
					findings = append(findings, Finding{
						Level: FindingError, TeamID: team.ID, TeamName: team.Name,
						Week: roster.Week, Slot: slot,
						Rule: "empty_slot", Detail: fmt.Sprintf("%s 轮换第 %d 周%s为空班", roster.Week, wi+1, slotLabel(slot)),
					})
				}
			}
			checkEmpty("primary", roster.Primary)
			checkEmpty("backup", roster.Backup)
			checkFuture := func(slot string, pids []string) {
				for _, pid := range pids {
					p := ds.Person(pid)
					if p == nil {
						return
					}
					if p.Status == model.StatusResigned || p.Status == model.StatusTransferred {
						findings = append(findings, Finding{
							Level: FindingError, TeamID: team.ID, TeamName: team.Name,
							Week: roster.Week, Slot: slot, PersonID: pid, PersonName: p.Name,
							Rule:   "inactive_person",
							Detail: fmt.Sprintf("%s %s 仍排在%s（轮换第 %d 周）", p.Name, statusText(p.Status), slotLabel(slot), wi+1),
						})
					}
					if l, onLeave := ds.OnLeave(pid, weekTime); onLeave {
						findings = append(findings, Finding{
							Level: FindingWarning, TeamID: team.ID, TeamName: team.Name,
							Week: roster.Week, Slot: slot, PersonID: pid, PersonName: p.Name,
							Rule:   "leave_conflict",
							Detail: fmt.Sprintf("%s 在 %s 请假（%s），但轮换表第 %d 周排了%s", p.Name, roster.Week, l.Reason, wi+1, slotLabel(slot)),
						})
					}
				}
			}
			checkFuture("primary", roster.Primary)
			checkFuture("backup", roster.Backup)
		}
	}

	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Level != findings[j].Level {
			return findings[i].Level == FindingError
		}
		if findings[i].TeamID != findings[j].TeamID {
			return findings[i].TeamID < findings[j].TeamID
		}
		return findings[i].Rule < findings[j].Rule
	})
	return dedupFindings(findings)
}

func slotLabel(slot string) string {
	switch slot {
	case "primary":
		return "主班"
	case "backup":
		return "备班"
	}
	if len(slot) > 11 && slot[:11] == "escalation:" {
		return "升级链「" + slot[11:] + "」"
	}
	return slot
}

func statusText(s model.PersonStatus) string {
	switch s {
	case model.StatusResigned:
		return "已离职"
	case model.StatusTransferred:
		return "已调岗"
	}
	return "已停用"
}

// WeekNTime 取 anchor 所在周之后第 n 个 ISO 周的周三中午，用于轮换表检查/展示
func WeekNTime(anchor time.Time, n int) time.Time {
	// 先回到 anchor 所在周的周一
	daysSinceMonday := (int(anchor.Weekday()) + 6) % 7
	monday := time.Date(anchor.Year(), anchor.Month(), anchor.Day(), 12, 0, 0, 0, anchor.Location()).
		AddDate(0, 0, -daysSinceMonday+n*7)
	return monday.AddDate(0, 0, 2) // 周三
}

func dedupFindings(in []Finding) []Finding {
	seen := map[string]bool{}
	out := make([]Finding, 0, len(in))
	for _, f := range in {
		key := fmt.Sprintf("%s|%s|%s|%s|%s", f.TeamID, f.Week, f.Slot, f.PersonID, f.Rule)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, f)
	}
	return out
}
