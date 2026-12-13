import { api } from "./api.js";

function formatHours(hours) {
  if (hours === null || hours === undefined) return "--";
  if (hours < 1) return `${Math.round(hours * 60)} min`;
  if (hours < 24) return `${hours.toFixed(1)} h`;
  const days = (hours / 24).toFixed(1);
  return `${days} d (${hours.toFixed(1)} h)`;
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

function renderMetricsContent(data) {
  const avgCompletion =
    data.completion?.average_percentage !== null && data.completion?.average_percentage !== undefined
      ? `${data.completion.average_percentage.toFixed(1)}%`
      : "--";

  const avgCycle = formatHours(data.cycle_time?.average_hours);
  const completedCount = data.cycle_time?.completed_tasks ?? 0;

  const stagesHtml = (data.stages || [])
    .map((stage) => {
      const tone = getWipTone(stage);
      const hasLimit = stage.wip_limit > 0;
      const pct = hasLimit
        ? Math.min(100, Math.round((stage.task_count / stage.wip_limit) * 100))
        : stage.task_count > 0
          ? 100
          : 0;

      const wipText = hasLimit
        ? `${stage.task_count} / ${stage.wip_limit}`
        : `${stage.task_count} (sin límite)`;

      return `
        <div class="metrics-stage-row">
          <div class="metrics-stage-top">
            <span class="metrics-stage-name">${stage.stage_name}</span>
            <div class="metrics-stage-meta">
              <strong>${wipText}</strong>
              <span class="metrics-badge metrics-badge--${tone}">${stage.wip_status || "ok"}</span>
            </div>
          </div>
          <div class="metrics-bar-track">
            <div class="metrics-bar-fill metrics-bar-fill--${tone}" style="width: ${pct}%"></div>
          </div>
        </div>
      `;
    })
    .join("");

  const cycleTasks = data.cycle_time?.tasks || [];
  const cycleTableHtml =
    cycleTasks.length > 0
      ? `
        <table class="metrics-table">
          <thead>
            <tr>
              <th>Tarjeta</th>
              <th>Cycle Time</th>
              <th>Finalizada</th>
            </tr>
          </thead>
          <tbody>
            ${cycleTasks
              .map(
                (t) => `
              <tr>
                <td>#${t.task_id}</td>
                <td>${formatHours(t.hours)}</td>
                <td>${formatDate(t.finished_at)}</td>
              </tr>
            `
              )
              .join("")}
          </tbody>
        </table>
      `
      : `<p class="metrics-empty">Aún no hay tareas completadas para calcular el cycle time.</p>`;

  return `
    <div class="metrics-kpis">
      <div class="metrics-kpi-card">
        <span class="metrics-kpi-label">Total tarjetas</span>
        <span class="metrics-kpi-value">${data.total_tasks ?? 0}</span>
      </div>
      <div class="metrics-kpi-card">
        <span class="metrics-kpi-label">Completadas</span>
        <span class="metrics-kpi-value">${completedCount}</span>
      </div>
      <div class="metrics-kpi-card">
        <span class="metrics-kpi-label">Avance promedio</span>
        <span class="metrics-kpi-value">${avgCompletion}</span>
      </div>
      <div class="metrics-kpi-card">
        <span class="metrics-kpi-label">Cycle Time prom.</span>
        <span class="metrics-kpi-value">${avgCycle}</span>
      </div>
    </div>

    <section class="metrics-section">
      <h3>Tarjetas por columna y WIP</h3>
      <div class="metrics-stage-list">
        ${stagesHtml || '<p class="metrics-empty">Sin columnas registradas.</p>'}
      </div>
    </section>

    <section class="metrics-section">
      <h3>Detalle de Cycle Time (tareas terminadas)</h3>
      ${cycleTableHtml}
    </section>
  `;
}

export async function openMetricsModal(boardId, boardName = "") {
  document.getElementById("metrics-backdrop")?.remove();

  const backdrop = document.createElement("div");
  backdrop.id = "metrics-backdrop";
  backdrop.className = "metrics-backdrop";
  backdrop.innerHTML = `
    <div class="metrics-modal" role="dialog" aria-modal="true" aria-labelledby="metrics-title">
      <div class="metrics-header">
        <h2 id="metrics-title"><span class="material-symbols-outlined" aria-hidden="true">monitoring</span> Métricas ${boardName ? `— ${boardName}` : ""}</h2>
        <button class="metrics-close" id="metrics-close-btn" aria-label="Cerrar">&times;</button>
      </div>
      <div class="metrics-body" id="metrics-body">
        <p class="metrics-empty">Cargando métricas…</p>
      </div>
    </div>
  `;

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
  backdrop.querySelector("#metrics-close-btn").addEventListener("click", close);
  document.addEventListener("keydown", onKeyDown);
  document.body.appendChild(backdrop);

  const bodyEl = backdrop.querySelector("#metrics-body");
  try {
    const data = await api.getBoardMetrics(boardId);
    bodyEl.innerHTML = renderMetricsContent(data);
  } catch (err) {
    bodyEl.innerHTML = `<p class="metrics-empty">No se pudieron cargar las métricas: ${err.message}</p>`;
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
        // Se maneja abajo si sigue sin boardId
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