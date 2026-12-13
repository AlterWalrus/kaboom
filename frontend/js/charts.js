const SVG_NS = "http://www.w3.org/2000/svg";
const STAGE_PALETTE = [
  "#22c55e",
  "#38bdf8",
  "#f59e0b",
  "#ff5520",
  "#a78bfa",
  "#94a3b8",
];

function svgEl(tag, attrs = {}) {
  const el = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs)) {
    el.setAttribute(k, String(v));
  }
  return el;
}

function toDayKey(date) {
  return date.toISOString().slice(0, 10);
}

function shortDay(dayKey) {
  const [, m, d] = dayKey.split("-");
  return `${d}/${m}`;
}

export function buildDailyTimeline(board, movements = []) {
  const stages = [...(board?.stages || [])].sort((a, b) => a.position - b.position);
  const tasks = board?.tasks || [];
  if (stages.length === 0 || tasks.length === 0) {
    return { days: [], stages, seriesByStage: new Map(), remaining: [] };
  }

  const movesByTask = new Map();
  for (const mv of movements) {
    if (!movesByTask.has(mv.task_id)) movesByTask.set(mv.task_id, []);
    movesByTask.get(mv.task_id).push(mv);
  }
  for (const list of movesByTask.values()) {
    list.sort((a, b) => new Date(a.moved_at) - new Date(b.moved_at));
  }

  let minTime = Date.now();
  for (const t of tasks) {
    const ts = new Date(t.created_at).getTime();
    if (!Number.isNaN(ts) && ts < minTime) minTime = ts;
  }

  const today = new Date();
  const start = new Date(minTime);
  start.setUTCHours(0, 0, 0, 0);
  const end = new Date(Date.UTC(today.getUTCFullYear(), today.getUTCMonth(), today.getUTCDate()));

  const maxStart = new Date(end);
  maxStart.setUTCDate(maxStart.getUTCDate() - 29);
  const effectiveStart = start < maxStart ? maxStart : start;

  const days = [];
  for (let d = new Date(effectiveStart); d <= end; d.setUTCDate(d.getUTCDate() + 1)) {
    days.push(toDayKey(d));
  }
  if (days.length === 1) {
    const prev = new Date(effectiveStart);
    prev.setUTCDate(prev.getUTCDate() - 1);
    days.unshift(toDayKey(prev));
  }

  const seriesByStage = new Map(stages.map((s) => [s.id, []]));
  const remaining = [];
  const doneStageId = stages[stages.length - 1].id;

  for (const dayKey of days) {
    const eod = new Date(`${dayKey}T23:59:59.999Z`).getTime();
    const counts = new Map(stages.map((s) => [s.id, 0]));

    for (const task of tasks) {
      const created = new Date(task.created_at).getTime();
      if (Number.isNaN(created) || created > eod) continue;

      const moves = movesByTask.get(task.id) || [];
      let stageId = moves.length > 0 ? moves[0].from_stage_id : task.stage_id;
      for (const mv of moves) {
        if (new Date(mv.moved_at).getTime() <= eod) {
          stageId = mv.to_stage_id;
        }
      }
      if (counts.has(stageId)) {
        counts.set(stageId, counts.get(stageId) + 1);
      }
    }

    let total = 0;
    for (const s of stages) {
      const c = counts.get(s.id) || 0;
      seriesByStage.get(s.id).push(c);
      total += c;
    }
    remaining.push(total - (counts.get(doneStageId) || 0));
  }

  return { days, stages, seriesByStage, remaining };
}

function createChartFrame(titleText, subtitleText) {
  const wrap = document.createElement("section");
  wrap.className = "metrics-section chart-card";

  const head = document.createElement("div");
  head.className = "chart-head";
  const h3 = document.createElement("h3");
  h3.textContent = titleText;
  const sub = document.createElement("span");
  sub.className = "chart-subtitle";
  sub.textContent = subtitleText;
  head.append(h3, sub);
  wrap.appendChild(head);
  return wrap;
}

function renderAxes(svg, days, maxY, w, h, pad) {
  const plotW = w - pad.left - pad.right;
  const plotH = h - pad.top - pad.bottom;

  const steps = Math.min(4, Math.max(1, maxY));
  for (let i = 0; i <= steps; i += 1) {
    const val = Math.round((maxY * i) / steps);
    const y = pad.top + plotH - (plotH * i) / steps;
    svg.appendChild(svgEl("line", { x1: pad.left, y1: y, x2: w - pad.right, y2: y, class: "chart-grid" }));
    const lbl = svgEl("text", { x: pad.left - 8, y: y + 3, "text-anchor": "end", class: "chart-axis-text" });
    lbl.textContent = String(val);
    svg.appendChild(lbl);
  }

  const labelStep = Math.max(1, Math.ceil(days.length / 6));
  days.forEach((day, idx) => {
    if (idx !== 0 && idx !== days.length - 1 && idx % labelStep !== 0) return;
    const x = pad.left + (plotW * idx) / Math.max(1, days.length - 1);
    const lbl = svgEl("text", { x, y: h - 8, "text-anchor": "middle", class: "chart-axis-text" });
    lbl.textContent = shortDay(day);
    svg.appendChild(lbl);
  });
}

export function renderCfdChart(timeline) {
  const card = createChartFrame("Diagrama de Flujo Acumulativo (CFD)", "Distribución diaria acumulada por etapa");
  const { days, stages, seriesByStage } = timeline;
  if (days.length === 0 || stages.length === 0) {
    const empty = document.createElement("p");
    empty.className = "metrics-empty";
    empty.textContent = "No hay suficientes tareas para construir el CFD.";
    card.appendChild(empty);
    return card;
  }

  const w = 680;
  const h = 230;
  const pad = { top: 14, right: 16, bottom: 28, left: 36 };
  const plotW = w - pad.left - pad.right;
  const plotH = h - pad.top - pad.bottom;

  const totals = days.map((_, idx) =>
    stages.reduce((acc, s) => acc + (seriesByStage.get(s.id)?.[idx] || 0), 0)
  );
  const maxY = Math.max(1, ...totals);

  const svg = svgEl("svg", { viewBox: `0 0 ${w} ${h}`, class: "chart-svg", role: "img", "aria-label": "Diagrama de flujo acumulativo" });
  renderAxes(svg, days, maxY, w, h, pad);

  // Stack from Done (last stage) at bottom to Backlog (first stage) at top.
  const ordered = [...stages].reverse();
  const cumulative = new Array(days.length).fill(0);

  ordered.forEach((stage, sIdx) => {
    const color = STAGE_PALETTE[sIdx % STAGE_PALETTE.length];
    const counts = seriesByStage.get(stage.id) || [];
    const prev = [...cumulative];
    for (let i = 0; i < days.length; i += 1) {
      cumulative[i] += counts[i] || 0;
    }

    const topPts = cumulative.map((val, i) => {
      const x = pad.left + (plotW * i) / Math.max(1, days.length - 1);
      const y = pad.top + plotH - (plotH * val) / maxY;
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    });
    const botPts = [...prev].reverse().map((val, rIdx) => {
      const i = days.length - 1 - rIdx;
      const x = pad.left + (plotW * i) / Math.max(1, days.length - 1);
      const y = pad.top + plotH - (plotH * val) / maxY;
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    });

    const d = `M ${topPts.join(" L ")} L ${botPts.join(" L ")} Z`;
    svg.appendChild(svgEl("path", { d, fill: color, "fill-opacity": "0.35", stroke: color, "stroke-width": "1.5" }));
  });

  card.appendChild(svg);

  const legend = document.createElement("div");
  legend.className = "chart-legend";
  ordered.forEach((stage, sIdx) => {
    const item = document.createElement("span");
    item.className = "chart-legend-item";
    const dot = document.createElement("span");
    dot.className = "chart-legend-dot";
    dot.style.background = STAGE_PALETTE[sIdx % STAGE_PALETTE.length];
    const lastCount = (seriesByStage.get(stage.id) || []).slice(-1)[0] ?? 0;
    item.append(dot, `${stage.stage_name} (${lastCount})`);
    legend.appendChild(item);
  });
  card.appendChild(legend);
  return card;
}

export function renderBurndownChart(timeline) {
  const card = createChartFrame("Gráfica Burndown", "Trabajo pendiente vs. tendencia ideal");
  const { days, remaining } = timeline;
  if (days.length === 0 || remaining.length === 0) {
    const empty = document.createElement("p");
    empty.className = "metrics-empty";
    empty.textContent = "No hay suficientes datos para generar el burndown.";
    card.appendChild(empty);
    return card;
  }

  const w = 680;
  const h = 210;
  const pad = { top: 14, right: 16, bottom: 28, left: 36 };
  const plotW = w - pad.left - pad.right;
  const plotH = h - pad.top - pad.bottom;
  const maxY = Math.max(1, ...remaining);

  const svg = svgEl("svg", { viewBox: `0 0 ${w} ${h}`, class: "chart-svg", role: "img", "aria-label": "Gráfica burndown" });
  renderAxes(svg, days, maxY, w, h, pad);

  const startVal = remaining[0];
  const x0 = pad.left;
  const y0 = pad.top + plotH - (plotH * startVal) / maxY;
  const xEnd = pad.left + plotW;
  const yEnd = pad.top + plotH;
  svg.appendChild(svgEl("line", { x1: x0, y1: y0, x2: xEnd, y2: yEnd, class: "chart-ideal-line" }));

  const pts = remaining.map((val, i) => {
    const x = pad.left + (plotW * i) / Math.max(1, days.length - 1);
    const y = pad.top + plotH - (plotH * val) / maxY;
    return [x, y, val];
  });

  const lineD = `M ${pts.map(([x, y]) => `${x.toFixed(1)},${y.toFixed(1)}`).join(" L ")}`;
  const areaD = `${lineD} L ${xEnd.toFixed(1)},${yEnd.toFixed(1)} L ${x0.toFixed(1)},${yEnd.toFixed(1)} Z`;

  svg.appendChild(svgEl("path", { d: areaD, class: "chart-burn-area" }));
  svg.appendChild(svgEl("path", { d: lineD, class: "chart-burn-line" }));

  pts.forEach(([x, y]) => {
    svg.appendChild(svgEl("circle", { cx: x.toFixed(1), cy: y.toFixed(1), r: "3", class: "chart-burn-dot" }));
  });

  card.appendChild(svg);

  const legend = document.createElement("div");
  legend.className = "chart-legend";
  const actual = document.createElement("span");
  actual.className = "chart-legend-item";
  const actualDot = document.createElement("span");
  actualDot.className = "chart-legend-dot";
  actualDot.style.background = "var(--brand-kaboom)";
  actual.append(actualDot, `Pendiente actual (${remaining[remaining.length - 1]})`);

  const ideal = document.createElement("span");
  ideal.className = "chart-legend-item";
  const idealLine = document.createElement("span");
  idealLine.className = "chart-legend-dash";
  ideal.append(idealLine, "Línea ideal");

  legend.append(actual, ideal);
  card.appendChild(legend);
  return card;
}
