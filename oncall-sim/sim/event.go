package sim

import (
	"container/heap"
	"time"

	"oncall-sim/model"
)

type EventType string

const (
	EvAlert   EventType = "alert"   // 告警到达
	EvSend    EventType = "send"    // 一次渠道通知发送
	EvTimeout EventType = "timeout" // 等待确认超时
	EvAck     EventType = "ack"     // 人员确认
	EvRecover EventType = "recover" // 告警恢复，事件关闭
	EvSimEnd  EventType = "sim_end" // 推演结束，强制收口
)

// Event 时间线上的每一个离散事件。所有统计都从这张事件表回放得到。
type Event struct {
	Seq        int64         `json:"seq"`
	At         time.Time     `json:"at"`
	Type       EventType     `json:"type"`
	IncidentID string        `json:"incidentId"`
	AlertID    string        `json:"alertId"`
	TeamID     string        `json:"teamId"`
	Hop        int           `json:"hop"` // 升级链环号（0=主班）
	Role       string        `json:"role"`
	PersonID   string        `json:"personId"`
	PersonName string        `json:"personName"`
	Channel    model.Channel `json:"channel"`
	Delivered  bool          `json:"delivered"` // 通知是否送达（人在且可触达）
	Noticed    bool          `json:"noticed"`   // 送达后是否被注意到（概率决定）
	WakesUp    bool          `json:"wakesUp"`   // 夜间电话且会被叫醒
	Night      bool          `json:"night"`
	Detail     string        `json:"detail"`
	Suppressed bool          `json:"suppressed"`
	Merged     bool          `json:"merged"`
	MergedInto string        `json:"mergedInto"`
	Gen        int64         `json:"gen"`      // 超时代数，旧超时事件据此作废
	Accepted   bool          `json:"accepted"` // ACK 是否被接受（迟到的确认会被拒绝）
}

// pq 按 (At, Seq) 排序的最小堆，保证同刻事件顺序确定
type pq []*Event

func (q pq) Len() int { return len(q) }
func (q pq) Less(i, j int) bool {
	if q[i].At.Equal(q[j].At) {
		return q[i].Seq < q[j].Seq
	}
	return q[i].At.Before(q[j].At)
}
func (q pq) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *pq) Push(x any)   { *q = append(*q, x.(*Event)) }
func (q *pq) Pop() any {
	old := *q
	n := len(old)
	it := old[n-1]
	old[n-1] = nil
	*q = old[:n-1]
	return it
}

type eventQueue struct {
	q   pq
	seq int64
}

func newEventQueue() *eventQueue {
	return &eventQueue{q: pq{}}
}

func (e *eventQueue) push(ev *Event) *Event {
	e.seq++
	ev.Seq = e.seq
	heap.Push(&e.q, ev)
	return ev
}

func (e *eventQueue) pop() *Event {
	if e.q.Len() == 0 {
		return nil
	}
	return heap.Pop(&e.q).(*Event)
}
