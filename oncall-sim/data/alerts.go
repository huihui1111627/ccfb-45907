package data

import (
	"time"

	"oncall-sim/model"
)

// AlertKind 告警是触发还是恢复
type AlertKind string

const (
	KindFire     = "fire"
	KindRecovery = "recovery"
)

func buildAlerts(start time.Time) []*model.Alert {
	alerts := []*model.Alert{
		// ---------- 严重告警 ----------
		// 20:10 一波支付抖动，20:24 自动恢复（没人确认就自愈了）
		{ID: "A001", Source: "pay-probe", TeamID: "payments", Severity: model.SevCritical, Title: "支付成功率跌至 88%", FiredAt: dt(2026, 11, 25, 20, 10)},
		{ID: "A002", Source: "pay-probe", TeamID: "payments", Severity: model.SevCritical, Title: "支付成功率恢复（自愈）", FiredAt: dt(2026, 11, 25, 20, 24), Kind: KindRecovery, RecoversID: "A001"},

		// 凌晨 01:12 的支付大故障：三个来源连环报，合并为同一个事件
		{ID: "A101", Source: "pay-probe", TeamID: "payments", Severity: model.SevCritical, Title: "支付成功率跌破 60%", FiredAt: dt(2026, 11, 26, 1, 12)},
		{ID: "A102", Source: "pay-api", TeamID: "payments", Severity: model.SevCritical, Title: "核心交易接口 5xx 比例 35%", FiredAt: dt(2026, 11, 26, 1, 14)},
		{ID: "A103", Source: "pay-callback", TeamID: "payments", Severity: model.SevCritical, Title: "支付回调大面积超时", FiredAt: dt(2026, 11, 26, 1, 19)},
		{ID: "A104", Source: "pay-recon", TeamID: "payments", Severity: model.SevWarning, Title: "对账延迟超过 10 分钟", FiredAt: dt(2026, 11, 26, 1, 15)},

		// 02:03 网关严重告警：主班林浩请假中
		{ID: "A201", Source: "gateway-probe", TeamID: "gateway", Severity: model.SevCritical, Title: "入口网关 5xx 错误率 18%", FiredAt: dt(2026, 11, 26, 2, 3)},

		// 03:42 数据库严重告警：数据平台团队
		{ID: "A301", Source: "db-monitor", TeamID: "data", Severity: model.SevCritical, Title: "订单库主库连接数打满", FiredAt: dt(2026, 11, 26, 3, 42)},

		// ---------- 普通告警（warning） ----------
		{ID: "W001", Source: "gateway-probe", TeamID: "gateway", Severity: model.SevWarning, Title: "网关 P99 延迟升高", FiredAt: dt(2026, 11, 25, 19, 40)},
		{ID: "W002", Source: "cache-monitor", TeamID: "gateway", Severity: model.SevWarning, Title: "缓存命中率低于阈值", FiredAt: dt(2026, 11, 25, 22, 50)},
		{ID: "W003", Source: "etl-monitor", TeamID: "data", Severity: model.SevWarning, Title: "ETL 批次积压", FiredAt: dt(2026, 11, 25, 23, 20)},
		{ID: "W004", Source: "db-monitor", TeamID: "data", Severity: model.SevWarning, Title: "慢查询数量异常", FiredAt: dt(2026, 11, 26, 0, 5)},
		{ID: "W005", Source: "cache-monitor", TeamID: "gateway", Severity: model.SevWarning, Title: "缓存节点内存偏高", FiredAt: dt(2026, 11, 26, 2, 30)},
		{ID: "W006", Source: "etl-monitor", TeamID: "data", Severity: model.SevWarning, Title: "实时任务消费滞后", FiredAt: dt(2026, 11, 26, 3, 10)},
		{ID: "W007", Source: "gateway-probe", TeamID: "gateway", Severity: model.SevWarning, Title: "TLS 证书 30 天内到期", FiredAt: dt(2026, 11, 26, 4, 2)},
		{ID: "W008", Source: "pay-api", TeamID: "payments", Severity: model.SevWarning, Title: "退款接口耗时升高", FiredAt: dt(2026, 11, 26, 5, 20)},
		{ID: "W009", Source: "db-monitor", TeamID: "data", Severity: model.SevWarning, Title: "从库复制延迟", FiredAt: dt(2026, 11, 26, 6, 5)},
		{ID: "W010", Source: "job-scheduler", TeamID: "data", Severity: model.SevWarning, Title: "定时任务失败重试", FiredAt: dt(2026, 11, 26, 7, 2)},

		// ---------- 吵闹源 info 告警 ----------
		// 网关日志：整晚 18 条，6 个来源轮流报
		{ID: "I001", Source: "gwlogs-1", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 25, 22, 3)},
		{ID: "I002", Source: "gwlogs-2", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 25, 22, 7)},
		{ID: "I003", Source: "gwlogs-3", TeamID: "gateway", Severity: model.SevInfo, Title: "单条日志超长", FiredAt: dt(2026, 11, 25, 22, 21)},
		{ID: "I004", Source: "gwlogs-1", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 25, 22, 44)},
		{ID: "I005", Source: "gwlogs-4", TeamID: "gateway", Severity: model.SevInfo, Title: "日志分片切换", FiredAt: dt(2026, 11, 25, 23, 2)},
		{ID: "I006", Source: "gwlogs-5", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 25, 23, 18)},
		{ID: "I007", Source: "gwlogs-2", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 25, 23, 49)},
		{ID: "I008", Source: "gwlogs-6", TeamID: "gateway", Severity: model.SevInfo, Title: "采集器重启", FiredAt: dt(2026, 11, 26, 0, 12)},
		{ID: "I009", Source: "gwlogs-3", TeamID: "gateway", Severity: model.SevInfo, Title: "单条日志超长", FiredAt: dt(2026, 11, 26, 0, 37)},
		{ID: "I010", Source: "gwlogs-1", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 26, 1, 2)},
		{ID: "I011", Source: "gwlogs-4", TeamID: "gateway", Severity: model.SevInfo, Title: "日志分片切换", FiredAt: dt(2026, 11, 26, 1, 31)},
		{ID: "I012", Source: "gwlogs-5", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 26, 1, 58)},
		{ID: "I013", Source: "gwlogs-2", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 26, 2, 27)},
		{ID: "I014", Source: "gwlogs-6", TeamID: "gateway", Severity: model.SevInfo, Title: "采集器重启", FiredAt: dt(2026, 11, 26, 2, 52)},
		{ID: "I015", Source: "gwlogs-3", TeamID: "gateway", Severity: model.SevInfo, Title: "单条日志超长", FiredAt: dt(2026, 11, 26, 3, 15)},
		{ID: "I016", Source: "gwlogs-1", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 26, 3, 49)},
		{ID: "I017", Source: "gwlogs-4", TeamID: "gateway", Severity: model.SevInfo, Title: "日志分片切换", FiredAt: dt(2026, 11, 26, 4, 20)},
		{ID: "I018", Source: "gwlogs-5", TeamID: "gateway", Severity: model.SevInfo, Title: "日志采集堆积", FiredAt: dt(2026, 11, 26, 4, 55)},

		// K8s 巡检：12 条
		{ID: "I101", Source: "k8s-watch-node", TeamID: "gateway", Severity: model.SevInfo, Title: "节点磁盘水位 72%", FiredAt: dt(2026, 11, 25, 22, 12)},
		{ID: "I102", Source: "k8s-watch-pod", TeamID: "gateway", Severity: model.SevInfo, Title: "Pod 重启计数+1", FiredAt: dt(2026, 11, 25, 22, 38)},
		{ID: "I103", Source: "k8s-watch-node", TeamID: "gateway", Severity: model.SevInfo, Title: "节点磁盘水位 74%", FiredAt: dt(2026, 11, 25, 23, 12)},
		{ID: "I104", Source: "k8s-watch-pod", TeamID: "gateway", Severity: model.SevInfo, Title: "Pod 重启计数+1", FiredAt: dt(2026, 11, 25, 23, 55)},
		{ID: "I105", Source: "k8s-watch-net", TeamID: "gateway", Severity: model.SevInfo, Title: "网络抖动探测", FiredAt: dt(2026, 11, 26, 0, 22)},
		{ID: "I106", Source: "k8s-watch-node", TeamID: "gateway", Severity: model.SevInfo, Title: "节点磁盘水位 76%", FiredAt: dt(2026, 11, 26, 0, 48)},
		{ID: "I107", Source: "k8s-watch-pod", TeamID: "gateway", Severity: model.SevInfo, Title: "Pod 重启计数+1", FiredAt: dt(2026, 11, 26, 1, 25)},
		{ID: "I108", Source: "k8s-watch-net", TeamID: "gateway", Severity: model.SevInfo, Title: "网络抖动探测", FiredAt: dt(2026, 11, 26, 2, 5)},
		{ID: "I109", Source: "k8s-watch-node", TeamID: "gateway", Severity: model.SevInfo, Title: "节点磁盘水位 78%", FiredAt: dt(2026, 11, 26, 2, 44)},
		{ID: "I110", Source: "k8s-watch-pod", TeamID: "gateway", Severity: model.SevInfo, Title: "Pod 重启计数+1", FiredAt: dt(2026, 11, 26, 3, 28)},
		{ID: "I111", Source: "k8s-watch-net", TeamID: "gateway", Severity: model.SevInfo, Title: "网络抖动探测", FiredAt: dt(2026, 11, 26, 4, 10)},
		{ID: "I112", Source: "k8s-watch-node", TeamID: "gateway", Severity: model.SevInfo, Title: "节点磁盘水位 80%", FiredAt: dt(2026, 11, 26, 4, 47)},

		// 调度器心跳：10 条
		{ID: "I201", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 25, 22, 27)},
		{ID: "I202", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 25, 23, 27)},
		{ID: "I203", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 0, 27)},
		{ID: "I204", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 1, 27)},
		{ID: "I205", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 2, 27)},
		{ID: "I206", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 3, 27)},
		{ID: "I207", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 4, 27)},
		{ID: "I208", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 5, 27)},
		{ID: "I209", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 6, 27)},
		{ID: "I210", Source: "job-scheduler", TeamID: "data", Severity: model.SevInfo, Title: "调度器心跳延迟", FiredAt: dt(2026, 11, 26, 7, 27)},

		// 其他零散 info
		{ID: "I301", Source: "cache-monitor", TeamID: "gateway", Severity: model.SevInfo, Title: "缓存 key 过期量上升", FiredAt: dt(2026, 11, 25, 23, 33)},
		{ID: "I302", Source: "cache-monitor", TeamID: "gateway", Severity: model.SevInfo, Title: "缓存 key 过期量上升", FiredAt: dt(2026, 11, 26, 1, 47)},
		{ID: "I303", Source: "etl-monitor", TeamID: "data", Severity: model.SevInfo, Title: "分区行数波动", FiredAt: dt(2026, 11, 26, 2, 14)},
		{ID: "I304", Source: "etl-monitor", TeamID: "data", Severity: model.SevInfo, Title: "分区行数波动", FiredAt: dt(2026, 11, 26, 4, 38)},
	}

	// 恢复类告警补上字段
	for _, a := range alerts {
		if a.Kind == "" {
			a.Kind = KindFire
		}
	}
	return alerts
}
