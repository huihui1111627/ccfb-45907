// 值班升级模拟前端：所有数字直接取自后端逐事件推演结果，不做二次计算
const state = {
  dataset: null,
  presets: [],
  presetKey: "baseline",
  sim: null,       // { config, result, findings }
  roster: null,
  compare: null,
  sevFilter: "all",
  keyword: "",
};

const $ = (sel) => document.querySelector(sel);
const fmtTime = (iso) => iso ? new Date(iso).toLocaleTimeString("zh-CN", { hour12: false, hour: "2-digit", minute: "2-digit", second: "2-digit" }) : "—";
const fmtHM = (iso) => iso ? new Date(iso).toLocaleString("zh-CN", { hour12: false, month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit" }) : "—";
const sevLabel = { critical: "严重", warning: "普通", info: "低级别" };
const statusLabel = { acked: "已确认", unacked: "未确认挂起", auto_resolved: "自动恢复" };
const chLabel = { message: "消息", sms: "短信", call: "电话" };

async function api(path, body) {
  const opt = body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {};
  const res = await fetch(path, opt);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

async function init() {
  [state.dataset, state.presets] = await Promise.all([
    api("/api/dataset"), api("/api/presets"),
  ]);
  const sel = $("#preset-select");
  sel.innerHTML = state.presets.map((p) => `<option value="${p.key}">${p.name}</option>`).join("");
  sel.value = state.presetKey;
  sel.addEventListener("change", async () => {
    state.presetKey = sel.value;
    await loadSim();
  });
  $("#rerun-btn").addEventListener("click", loadSim);
  $("#compare-btn").addEventListener("click", loadCompare);

  document.querySelectorAll(".tab").forEach((tab) => {
    tab.addEventListener("click", () => switchTab(tab.dataset.tab));
  });
  document.querySelectorAll("#sev-chips .chip").forEach((chip) => {
    chip.addEventListener("click", () => {
      document.querySelectorAll("#sev-chips .chip").forEach((c) => c.classList.remove("active"));
      chip.classList.add("active");
      state.sevFilter = chip.dataset.sev;
      renderIncidents();
    });
  });
  $("#inc-filter").addEventListener("input", (e) => {
    state.keyword = e.target.value.trim().toLowerCase();
    renderIncidents();
  });
  $("#drawer-close").addEventListener("click", () => $("#drawer").classList.add("hidden"));

  await loadSim();
}

async function loadSim() {
  const [sim, roster] = await Promise.all([
    api("/api/sim", { preset: state.presetKey }),
    api("/api/roster", { preset: state.presetKey }),
  ]);
  state.sim = sim;
  state.roster = roster;
  renderAll();
}

async function loadCompare() {
  state.compare = await api("/api/sim/compare");
  switchTab("overview");
  renderCompare();
}

function switchTab(name) {
  document.querySelectorAll(".tab").forEach((t) => t.classList.toggle("active", t.dataset.tab === name));
  document.querySelectorAll(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === `tab-${name}`));
}

function renderAll() {
  const { result, config, findings } = state.sim;
  $("#window-label").textContent =
    `推演窗口 ${fmtHM(config.start)} ~ ${fmtHM(config.end)}（夜间 ${config.nightStartHour}:00–次日 ${config.nightEndHour}:00） · 当前策略：${config.name}`;
  renderKPI(result);
  renderCriticalTable(result);
  renderNoise(result);
  renderIncidents();
  renderRoster();
  renderFindings(findings);
  renderPeople();
  renderWakes(result);
  $("#config-json").textContent = JSON.stringify(config, null, 2);
  if (state.compare) renderCompare();
}

// ---------------- KPI ----------------

function renderKPI(r) {
  const k = r.kpi;
  const cards = [
    { label: "原始告警", num: k.alertsTotal },
    { label: "合并 / 抑制", num: `${k.mergedCount} / ${k.suppressedCount}` },
    { label: "生成事件", num: k.incidentsTotal },
    { label: "通知发送总数", num: k.notifications },
    { label: "严重告警", num: `${k.criticalAcked}/${k.criticalTotal} 已确认`, cls: k.criticalStuck ? "bad" : "good" },
    { label: "严重告警卡住", num: k.criticalStuck, cls: k.criticalStuck ? "bad" : "good" },
    { label: "5 分钟内确认", num: `${k.criticalWithin5Min}/${k.criticalTotal}`, cls: k.criticalWithin5Min === k.criticalTotal ? "good" : "warn" },
    { label: "严重确认 平均/最长(分)", num: `${k.criticalAvgConfirmMin} / ${k.criticalMaxConfirmMin}` },
    { label: "夜间叫醒电话", num: k.totalWakeCalls, cls: k.totalWakeCalls > 5 ? "warn" : "" },
    { label: "普通告警夜间电话", num: k.warningNightCalls, cls: k.warningNightCalls ? "bad" : "good" },
  ];
  $("#kpi-cards").innerHTML = cards.map((c) =>
    `<div class="kpi ${c.cls || ""}"><div class="label">${c.label}</div><div class="num">${c.num}</div></div>`).join("");
}

function renderCriticalTable(r) {
  const rows = r.incidents.filter((i) => i.severity === "critical").map((i) => `
    <tr>
      <td><span class="badge critical">严重</span> ${i.id}</td>
      <td>${i.teamName}</td>
      <td>${fmtHM(i.firstAt)}</td>
      <td><span class="badge ${i.status}">${statusLabel[i.status] || i.status}</span></td>
      <td>${i.ackByName || "—"}</td>
      <td>${i.ackRole ? `第 ${i.ackHop + 1} 环 · ${i.ackRole}` : "—"}</td>
      <td>${i.confirmMin != null ? `<strong class="${i.confirmMin <= 5 ? "within5" : "over5"}">${i.confirmMin.toFixed(1)} 分</strong>` : "—"}</td>
      <td>${i.alertCount}</td>
    </tr>`).join("");
  $("#critical-table tbody").innerHTML = rows;
}

function renderCompare() {
  if (!state.compare) return;
  const metrics = [
    ["严重告警确认率", (c) => `${c.result.kpi.criticalAcked}/${c.result.kpi.criticalTotal}`],
    ["卡住的严重告警", (c) => c.result.kpi.criticalStuck],
    ["5 分钟内确认", (c) => `${c.result.kpi.criticalWithin5Min}/${c.result.kpi.criticalTotal}`],
    ["平均确认(分)", (c) => c.result.kpi.criticalAvgConfirmMin],
    ["最长确认(分)", (c) => c.result.kpi.criticalMaxConfirmMin],
    ["通知发送总数", (c) => c.result.kpi.notifications],
    ["夜间叫醒电话", (c) => c.result.kpi.totalWakeCalls],
    ["普通告警夜间电话", (c) => c.result.kpi.warningNightCalls],
    ["抑制 / 合并", (c) => `${c.result.kpi.suppressedCount} / ${c.result.kpi.mergedCount}`],
    ["排班检查问题数", (c) => c.findings.filter((f) => f.level === "error").length],
  ];
  $("#compare-table").innerHTML = `<div class="compare-grid">
    ${state.compare.map((c) => `
      <div class="compare-col">
        <h3>${c.config.name}</h3>
        ${metrics.map(([label, fn]) => `<div class="compare-metric"><span>${label}</span><span class="v">${fn(c)}</span></div>`).join("")}
      </div>`).join("")}
  </div>`;
}

// ---------------- 降噪明细 ----------------

function renderNoise(r) {
  const suppressed = r.suppressed || [];
  const merged = r.events.filter((e) => e.merged);
  const rows = [
    ...suppressed.map((e) => ({ at: e.at, kind: e.detail.startsWith("吵闹源限流") ? "限流" : "抑制", detail: e.detail, target: "" })),
    ...merged.map((e) => ({ at: e.at, kind: "合并", detail: e.detail, target: e.mergedInto })),
  ].sort((a, b) => new Date(a.at) - new Date(b.at));
  $("#noise-list").innerHTML = rows.length ? `
    <table><thead><tr><th>时间</th><th>类型</th><th>说明</th><th>去向</th></tr></thead>
    <tbody>${rows.map((x) => `<tr>
      <td>${fmtHM(x.at)}</td>
      <td><span class="badge ${x.kind === "抑制" || x.kind === "限流" ? "warning-level" : "info"}">${x.kind}</span></td>
      <td>${x.detail}</td>
      <td class="hint">${x.target || "不产生通知"}</td>
    </tr>`).join("")}</tbody></table>`
    : `<p class="hint">当前策略没有启用降噪，所有告警直接进入通知流程。</p>`;
}

// ---------------- 事件列表 + 时间线抽屉 ----------------

function renderIncidents() {
  const list = state.sim.result.incidents.filter((i) => {
    if (state.sevFilter !== "all" && i.severity !== state.sevFilter) return false;
    if (state.keyword) {
      const hay = `${i.id} ${i.title} ${i.ackByName} ${i.teamName}`.toLowerCase();
      if (!hay.includes(state.keyword)) return false;
    }
    return true;
  });
  $("#incident-list").innerHTML = list.map((i) => {
    const confirm = i.confirmMin != null
      ? `<span class="incident-confirm ${i.confirmMin <= 5 ? "within5" : "over5"}">${i.confirmMin.toFixed(1)} 分确认</span>`
      : (i.stuck ? `<span class="incident-confirm over5">卡在第 ${i.stuckHop + 1} 环</span>` : "");
    return `<div class="incident-card" data-id="${i.id}">
      <div class="incident-head">
        <span class="badge ${i.severity}">${sevLabel[i.severity]}</span>
        <span class="incident-title">${i.title}</span>
        <span class="badge ${i.status}">${statusLabel[i.status] || i.status}</span>
        ${confirm}
      </div>
      <div class="incident-meta">
        <span>${i.id}</span><span>${i.teamName}</span>
        <span>首条 ${fmtHM(i.firstAt)}</span>
        <span>合并告警 ${i.alertCount} 条</span>
        <span>通知 ${i.notifications.length} 次</span>
        ${i.ackByName ? `<span>确认人：${i.ackByName}（${i.ackRole}）</span>` : ""}
        ${i.stuck ? `<span style="color:var(--crit)">${i.stuckDetail}</span>` : ""}
      </div>
    </div>`;
  }).join("") || `<p class="hint">没有匹配的事件</p>`;
  document.querySelectorAll(".incident-card").forEach((card) => {
    card.addEventListener("click", () => openDrawer(card.dataset.id));
  });
}

function openDrawer(id) {
  const inc = state.sim.result.incidents.find((x) => x.id === id);
  $("#drawer").classList.remove("hidden");
  $("#drawer-title").innerHTML = `<span class="badge ${inc.severity}">${sevLabel[inc.severity]}</span> ${inc.title} <span class="hint">${inc.id}</span>`;

  const summary = `
    <div class="panel" style="margin-bottom:14px">
      <div class="compare-metric"><span>团队</span><span class="v">${inc.teamName}</span></div>
      <div class="compare-metric"><span>首条告警</span><span class="v">${fmtHM(inc.firstAt)}</span></div>
      <div class="compare-metric"><span>状态</span><span class="v"><span class="badge ${inc.status}">${statusLabel[inc.status] || inc.status}</span></span></div>
      ${inc.confirmMin != null ? `<div class="compare-metric"><span>确认耗时</span><span class="v ${inc.confirmMin <= 5 ? "within5" : "over5"}">${inc.confirmMin.toFixed(1)} 分钟</span></div>` : ""}
      ${inc.ackByName ? `<div class="compare-metric"><span>确认人 / 环节 / 渠道</span><span class="v">${inc.ackByName} · 第${inc.ackHop + 1}环${inc.ackRole} · ${chLabel[inc.ackChannel] || inc.ackChannel}</span></div>` : ""}
      ${inc.stuck ? `<div class="compare-metric"><span>卡住位置</span><span class="v over5">第 ${inc.stuckHop + 1} 环「${inc.stuckRole}」</span></div>
        <div class="compare-metric"><span>原因</span><span class="v over5">${inc.stuckDetail}</span></div>` : ""}
      <div class="compare-metric"><span>合并的原始告警</span><span class="v">${inc.alertIds.join("、")}（${inc.alertCount} 条）</span></div>
    </div>`;

  const hops = `<h2>升级链各环</h2>${inc.hops.map((h) => `
    <div class="hop-block ${h.status}">
      <div class="hop-title">第 ${h.hop + 1} 环 · ${h.role}
        <span class="badge ${h.status === "ok" ? "acked" : h.status === "failed" ? "unacked" : "warning-level"}">
          ${h.status === "ok" ? "已确认" : h.status === "failed" ? "无法送达" : "超时升级"}
        </span>
        <span class="hint">${h.personNames.join("、") || "无人"}</span>
      </div>
      ${h.notifications.map((n) => `
        <div class="channel-row">
          <span class="ch-name">${chLabel[n.channel] || n.channel}</span>
          <span>${fmtTime(n.at)}</span>
          <span>${n.personName || "—"}</span>
          <span style="color:${n.delivered ? (n.noticed ? "var(--ok)" : "var(--warn)") : "var(--crit)"}">
            ${n.delivered ? (n.noticed ? (n.wakesUp ? "已叫醒，待确认" : "已注意到，待确认") : "未被注意到") : "未送达"}
          </span>
          <span class="hint">${n.detail || ""}</span>
        </div>`).join("") || `<p class="hint">该环没有发出通知</p>`}
    </div>`).join("")}`;

  const timeline = `<h2>逐事件时间线（确认时间即由此回放）</h2><div class="timeline">
    ${inc.timeline.map((ev) => {
      const cls = ev.type === "ack" ? "ack" : ev.type === "send" ? (ev.delivered ? "send" : "fail") :
        ev.type === "timeout" ? "timeout" : ev.type === "alert" ? "alert" : "recover";
      const icon = { alert: "🚨", send: "📨", timeout: "⏱", ack: "✅", recover: "♻️", sim_end: "🏁" }[ev.type] || "•";
      return `<div class="tl-item ${cls}">
        <span class="tl-time">${fmtTime(ev.at)}</span>
        <div class="tl-text">${icon} ${ev.detail || eventFallback(ev)}</div>
        ${ev.personName ? `<div class="tl-sub">${ev.role ? ev.role + " · " : ""}${ev.personName}${ev.channel ? " · " + (chLabel[ev.channel] || ev.channel) : ""}${ev.night ? " · 夜间" : ""}</div>` : ""}
      </div>`;
    }).join("")}
  </div>`;

  $("#drawer-body").innerHTML = summary + hops + timeline;
}

function eventFallback(ev) {
  switch (ev.type) {
    case "alert": return ev.merged ? "告警合并" : "告警到达";
    case "timeout": return "等待确认超时";
    case "ack": return ev.accepted ? "确认事件" : "迟到的确认被忽略";
    default: return ev.type;
  }
}

// ---------------- 排班日历 ----------------

function renderRoster() {
  $("#roster-calendar").innerHTML = `<div class="roster-grid">
    ${state.roster.map((team) => `
      <div class="roster-team">
        <h3>${team.name}</h3>
        ${team.weeks.map((w) => `
          <div class="week-row">
            <span class="week-label">${w.week}${w.isCurrent ? " ◀本周" : ""}</span>
          </div>
          <div class="week-row"><span class="slot-tag">主班</span>${w.primary.map(personChip).join("")}</div>
          <div class="week-row"><span class="slot-tag">备班</span>${w.backup.map(personChip).join("")}</div>
          <div class="week-row" style="align-items:flex-start">
            <span class="slot-tag">升级链</span>
            <div style="display:flex;flex-direction:column;gap:4px">
              ${w.escalation.map((e) => `<div><span class="hint">${e.role}：</span>${e.persons.map(personChip).join("")}</div>`).join("")}
            </div>
          </div>`).join("")}
      </div>`).join("")}
  </div>`;
}

function personChip(p) {
  const title = p.note ? ` title="${p.note}"` : "";
  return `<span class="person-chip ${p.flag}"${title}>${p.name}${p.note ? ` · ${p.note}` : ""}</span>`;
}

// ---------------- 检查结果 ----------------

function renderFindings(findings) {
  $("#findings-summary").textContent = findings.length ? `共 ${findings.length} 项（错误 ${findings.filter((f) => f.level === "error").length} / 警告 ${findings.filter((f) => f.level === "warning").length}）` : "无问题";
  $("#findings-list").innerHTML = findings.length ? findings.map((f) => `
    <div class="finding ${f.level}">
      <span>${f.level === "error" ? "❌" : "⚠️"}</span>
      <div>
        <strong>${f.teamName}</strong> <span class="hint">${f.week} · ${f.slot}</span>
        <div>${f.detail}</div>
      </div>
    </div>`).join("") : `<p class="hint">当前策略的排班没有检查出问题 ✅</p>`;
}

// ---------------- 人员 ----------------

function renderPeople() {
  const teams = Object.fromEntries(state.dataset.teams.map((t) => [t.id, t.name]));
  const statusText = { active: "在职", transferred: "已调岗", resigned: "已离职" };
  $("#people-list").innerHTML = `<div class="people-grid">
    ${state.dataset.persons.map((p) => {
      const leave = state.dataset.leaves.find((l) => l.personId === p.id);
      const unr = state.dataset.unreachable.find((u) => u.personId === p.id);
      const danger = p.status !== "active";
      return `<div class="person-card">
        <div class="name">${p.name} <span class="tag">[${teams[p.teamId] || p.teamId}] · ${statusText[p.status] || p.status}</span></div>
        ${leave ? `<div class="person-chip danger" style="margin-top:6px">请假：${leave.reason}（${fmtHM(leave.start)} ~ ${fmtHM(leave.end)}）</div>` : ""}
        ${unr ? `<div class="person-chip warn" style="margin-top:6px">${unr.reason}（${fmtHM(unr.start)} ~ ${fmtHM(unr.end)}）</div>` : ""}
        <div class="prob-row"><span>消息 白天/夜间注意率</span><span>${pct(p.behaviors.message.probDay)} / ${pct(p.behaviors.message.probNight)}</span></div>
        <div class="prob-row"><span>短信 白天/夜间注意率</span><span>${pct(p.behaviors.sms.probDay)} / ${pct(p.behaviors.sms.probNight)}</span></div>
        <div class="prob-row"><span>电话 白天/夜间注意率</span><span>${pct(p.behaviors.call.probDay)} / ${pct(p.behaviors.call.probNight)}</span></div>
        <div class="prob-row"><span>电话响应耗时(分)</span><span>${p.behaviors.call.latMin} ~ ${p.behaviors.call.latMax}</span></div>
      </div>`;
    }).join("")}
  </div>`;
}

function pct(x) { return Math.round(x * 100) + "%"; }

// ---------------- 叫醒统计 ----------------

function renderWakes(r) {
  const max = Math.max(1, ...r.wakeStats.map((w) => w.wakeCalls));
  $("#wake-list").innerHTML = r.wakeStats.length ? `
    <div class="wake-row" style="font-weight:600;color:var(--muted)">
      <span>人员</span><span>团队</span><span>叫醒 / 夜间电话</span><span>占比</span>
    </div>
    ${r.wakeStats.map((w) => `
      <div class="wake-row">
        <span>${w.personName}</span>
        <span class="hint">${w.teamName}</span>
        <span><strong>${w.wakeCalls}</strong> / ${w.allCalls}</span>
        <span><div class="wake-bar ${w.wakeCalls ? "" : "zero"}" style="width:${Math.round((w.wakeCalls / max) * 100)}%"></div></span>
      </div>`).join("")}`
    : `<p class="hint">本策略下没有夜间电话。</p>`;
}

init().catch((e) => {
  document.body.insertAdjacentHTML("afterbegin", `<div style="padding:20px;color:var(--crit)">加载失败：${e.message}</div>`);
});
