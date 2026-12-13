import { api } from "./api.js";
import { buildDailyTimeline, renderBurndownChart, renderCfdChart } from "./charts.js";
import { formatHours } from "./format.js";
import { icon } from "./icons.js";

function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined && text !== null) node.textContent = String(text);
  return node;
}

function formatDate(iso) {
  if (!iso) return "--";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString("es-MX");
}

function getWipTone(stage) {
  if (!stage.wip_limit || stage.wip_limit <= 0) return "neutral";
  const status = String(stage.wip_status || "").toLowerCase();
  if (status.includes("exceed") || status.includes("over") || stage.task_count > stage.wip_limit) {
    return "danger";
  }
  if (status.includes("full") || status.includes("limit") || stage.task_count === stage.wip_limit) {
    return "warn";
  }
  return "ok";
}

function buildKpiCard(label, value) {
  const card = el("div", "metrics-kpi-card");
  card.append(el("span", "metrics-kpi-label", label), el("span", "metrics-kpi-value", value));
  return card;
}

function buildStageRow(stage) {
  const tone = getWipTone(stage);
  const hasLimit = stage.wip_limit > 0;
  const pct = hasLimit
    ? Math.min(100, Math.round((stage.task_count / stage.wip_limit) * 100))
    : stage.task_count > 0
      ? 100
      : 0;
  const wipText = hasLimit ? `${stage.task_count} / ${stage.wip_limit}` : `${stage.task_count} (sin límite)`;

  const row = el("div", "metrics-stage-row");
  const top = el("div", "metrics-stage-top");
  const meta = el("div", "metrics-stage-meta");
  meta.append(el("strong", "", wipText), el("span", `metrics-badge metrics-badge--${tone}`, stage.wip_status || "ok"));
  top.append(el("span", "metrics-stage-name", stage.stage_name), meta);

  const track = el("div", "metrics-bar-track");
  const fill = el("div", `metrics-bar-fill metrics-bar-fill--${tone}`);
  fill.style.width = `${pct}%`;
  track.appendChild(fill);

  row.append(top, track);
  return row;
}

function buildCycleTable(cycleTasks) {
  if (cycleTasks.length === 0) {
    return el("p", "metrics-empty", "Aún no hay tareas completadas para calcular el cycle time.");
  }

  const table = el("table", "metrics-table");
  const thead = el("thead");
  const headRow = el("tr");
  ["Tarjeta", "Cycle Time", "Finalizada"].forEach((col) => headRow.appendChild(el("th", "", col)));
  thead.appendChild(headRow);

  const tbody = el("tbody");
  cycleTasks.forEach((t) => {
    const tr = el("tr");
    tr.append(
      el("td", "", `#${t.task_id}`),
      el("td", "", formatHours(t.hours)),
      el("td", "", formatDate(t.finished_at))
    );
    tbody.appendChild(tr);
  });

  table.append(thead, tbody);
  return table;
}

function buildSummaryPane(data) {
  const pane = el("div", "metrics-pane");
  const avgCompletion =
    data.completion?.average_percentage !== null && data.completion?.average_percentage !== undefined
      ? `${data.completion.average_percentage.toFixed(1)}%`
      : "--";
  const avgCycle = formatHours(data.cycle_time?.average_hours);
  const completedCount = data.cycle_time?.completed_tasks ?? 0;

  const kpis = el("div", "metrics-kpis");
  kpis.append(
    buildKpiCard("Total tarjetas", data.total_tasks ?? 0),
    buildKpiCard("Completadas", completedCount),
    buildKpiCard("Avance promedio", avgCompletion),
    buildKpiCard("Cycle Time prom.", avgCycle)
  );

  const stagesSection = el("section", "metrics-section");
  stagesSection.appendChild(el("h3", "", "Tarjetas por columna y WIP"));
  const stageList = el("div", "metrics-stage-list");
  if ((data.stages || []).length > 0) {
    data.stages.forEach((s) => stageList.appendChild(buildStageRow(s)));
  } else {
    stageList.appendChild(el("p", "metrics-empty", "Sin columnas registradas."));
  }
  stagesSection.appendChild(stageList);

  const cycleSection = el("section", "metrics-section");
  cycleSection.append(
    el("h3", "", "Detalle de Cycle Time (tareas terminadas)"),
    buildCycleTable(data.cycle_time?.tasks || [])
  );

  pane.append(kpis, stagesSection, cycleSection);
  return pane;
}

export async function openMetricsModal(boardId, boardName = "") {
  document.getElementById("metrics-backdrop")?.remove();

  const backdrop = el("div", "metrics-backdrop");
  backdrop.id = "metrics-backdrop";

  const modal = el("div", "metrics-modal");
  modal.setAttribute("role", "dialog");
  modal.setAttribute("aria-modal", "true");
  modal.setAttribute("aria-labelledby", "metrics-title");

  const header = el("div", "metrics-header");
  const title = el("h2");
  title.id = "metrics-title";
  title.append(icon("monitoring"), ` Métricas${boardName ? ` — ${boardName}` : ""}`);

  const closeBtn = el("button", "metrics-close", "×");
  closeBtn.type = "button";
  closeBtn.setAttribute("aria-label", "Cerrar");
  header.append(title, closeBtn);

  const bodyEl = el("div", "metrics-body");
  bodyEl.appendChild(el("p", "metrics-empty", "Cargando métricas…"));

  modal.append(header, bodyEl);
  backdrop.appendChild(modal);

  const close = () => {
    backdrop.remove();
    document.removeEventListener("keydown", onKeyDown);
  };
  const onKeyDown = (e) => {
    if (e.key === "Escape") close();
  };

  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });
  closeBtn.addEventListener("click", close);
  document.addEventListener("keydown", onKeyDown);
  document.body.appendChild(backdrop);

  try {
    const [data, board, movements] = await Promise.all([
      api.getBoardMetrics(boardId),
      api.getBoard(boardId),
      api.listBoardMovements(boardId),
    ]);
    const timeline = buildDailyTimeline(board, movements);

    const tabs = el("div", "metrics-tabs");
    const summaryTab = el("button", "metrics-tab active", "Resumen y WIP");
    summaryTab.type = "button";
    const chartsTab = el("button", "metrics-tab", "Gráficas avanzadas");
    chartsTab.type = "button";
    tabs.append(summaryTab, chartsTab);

    const summaryPane = buildSummaryPane(data);
    const chartsPane = el("div", "metrics-pane");
    chartsPane.hidden = true;
    chartsPane.append(renderCfdChart(timeline), renderBurndownChart(timeline));

    summaryTab.addEventListener("click", () => {
      summaryTab.classList.add("active");
      chartsTab.classList.remove("active");
      summaryPane.hidden = false;
      chartsPane.hidden = true;
    });

    chartsTab.addEventListener("click", () => {
      chartsTab.classList.add("active");
      summaryTab.classList.remove("active");
      chartsPane.hidden = false;
      summaryPane.hidden = true;
    });

    bodyEl.replaceChildren(tabs, summaryPane, chartsPane);
  } catch (err) {
    bodyEl.replaceChildren(el("p", "metrics-empty", `No se pudieron cargar las métricas: ${err.message}`));
  }
}

function initMetricsButton() {
  const btn = document.getElementById("open-metrics-btn");
  if (!btn) return;

  btn.addEventListener("click", async () => {
    const select = document.getElementById("board-select");
    let boardId = select?.value;
    let boardName = select?.options?.[select.selectedIndex]?.text || "";

    if (!boardId) {
      try {
        const res = await api.listBoards();
        const boards = Array.isArray(res) ? res : res?.boards || res?.data || [];
        if (boards.length > 0) {
          boardId = boards[0].id;
          boardName = boards[0].name || "";
        }
      } catch {
        // Handled below if still missing
      }
    }

    if (!boardId) {
      alert("Selecciona un tablero primero para ver sus métricas.");
      return;
    }

    openMetricsModal(boardId, boardName);
  });
}

initMetricsButton();
