import { api } from "./api.js";

function escapeHtml(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function formatDate(iso) {
  if (!iso) return "--";
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? iso : d.toLocaleString("es-MX");
}

function describeActivity(item) {
  const p = item.payload || {};
  const taskTag = item.task_id ? `<strong>#${item.task_id}</strong>` : "";

  switch (item.action_type) {
    case "board_created":
      return {
        icon: "dashboard",
        text: `Creó el tablero <strong>${escapeHtml(p.board_name || "")}</strong>`,
      };
    case "board_updated":
      return {
        icon: "edit",
        text: `Actualizó los datos del tablero`,
      };
    case "stage_created":
      return {
        icon: "add",
        text: `Agregó la columna <strong>${escapeHtml(p.stage_name || "")}</strong>`,
      };
    case "stage_updated":
      return {
        icon: "settings",
        text: `Actualizó la columna <strong>${escapeHtml(p.stage_name || "")}</strong>${
          p.wip_limit !== undefined ? ` (WIP: ${p.wip_limit === 0 ? "sin límite" : p.wip_limit})` : ""
        }`,
      };
    case "stage_deleted":
      return {
        icon: "delete",
        text: `Eliminó la columna <strong>${escapeHtml(p.stage_name || "")}</strong>`,
      };
    case "task_created":
      return {
        icon: "add_circle",
        text: `Creó la tarjeta ${taskTag} <strong>${escapeHtml(p.title || "")}</strong>`,
      };
    case "task_updated": {
      const fields = Array.isArray(p.fields) && p.fields.length > 0 ? ` (${escapeHtml(p.fields.join(", "))})` : "";
      return {
        icon: "edit_note",
        text: `Editó la tarjeta ${taskTag}${fields}`,
      };
    }
    case "task_moved":
      return {
        icon: "arrow_forward",
        text: `Movió la tarjeta ${taskTag} a otra columna`,
      };
    case "task_assigned":
      return {
        icon: "person",
        text:
          p.assignee_id === null || p.assignee_id === undefined
            ? `Quitó la asignación de la tarjeta ${taskTag}`
            : `Asignó la tarjeta ${taskTag} al usuario #${escapeHtml(p.assignee_id)}`,
      };
    case "task_deleted":
      return {
        icon: "delete",
        text: `Eliminó la tarjeta ${taskTag} <strong>${escapeHtml(p.title || "")}</strong>`,
      };
    case "label_added":
      return {
        icon: "label",
        text: `Agregó una etiqueta a la tarjeta ${taskTag}`,
      };
    case "label_removed":
      return {
        icon: "label_off",
        text: `Quitó una etiqueta de la tarjeta ${taskTag}`,
      };
    default:
      return {
        icon: "push_pin",
        text: `Acción: ${escapeHtml(item.action_type || "evento")} ${taskTag}`,
      };
  }
}

function renderActivityList(activities) {
  if (!Array.isArray(activities) || activities.length === 0) {
    return `<p class="activity-empty">Aún no hay actividad registrada en este tablero.</p>`;
  }

  return `
    <ul class="activity-list">
      ${activities
        .map((item) => {
          const { icon, text } = describeActivity(item);
          const actor = item.user?.user_name ? `@${escapeHtml(item.user.user_name)}` : "Sistema";
          return `
            <li class="activity-item">
              <div class="activity-icon" aria-hidden="true"><span class="material-symbols-outlined">${icon}</span></div>
              <div class="activity-content">
                <p class="activity-text">${text}</p>
                <div class="activity-meta">
                  <span>Por <strong>${actor}</strong></span>
                  <span>•</span>
                  <span>${formatDate(item.created_at)}</span>
                </div>
              </div>
            </li>
          `;
        })
        .join("")}
    </ul>
  `;
}

function renderMovementsList(movements) {
  if (!Array.isArray(movements) || movements.length === 0) {
    return `<p class="activity-empty">Ninguna tarjeta activa ha cambiado de columna todavía.</p>`;
  }

  return `
    <ul class="activity-list">
      ${movements
        .map((m) => {
          const actor = m.user?.user_name ? `@${escapeHtml(m.user.user_name)}` : "Sistema";
          const fromName = m.from_stage?.stage_name ? escapeHtml(m.from_stage.stage_name) : "Origen";
          const toName = m.to_stage?.stage_name ? escapeHtml(m.to_stage.stage_name) : "Destino";
          return `
            <li class="activity-item">
              <div class="activity-icon" aria-hidden="true"><span class="material-symbols-outlined">swap_horiz</span></div>
              <div class="activity-content">
                <p class="activity-text">
                  <strong>#${m.task_id} ${escapeHtml(m.task_title || "")}</strong>
                </p>
                <div class="activity-meta">
                  <span class="stage-pill">${fromName}</span>
                  <span>→</span>
                  <span class="stage-pill">${toName}</span>
                  <span>•</span>
                  <span>Por <strong>${actor}</strong></span>
                  <span>•</span>
                  <span>${formatDate(m.moved_at)}</span>
                </div>
              </div>
            </li>
          `;
        })
        .join("")}
    </ul>
  `;
}

export async function openActivityModal(boardId, boardName = "") {
  document.getElementById("activity-modal-overlay")?.remove();

  const overlay = document.createElement("div");
  overlay.id = "activity-modal-overlay";
  overlay.className = "activity-modal-overlay is-open";
  overlay.innerHTML = `
    <div class="activity-modal" role="dialog" aria-modal="true" aria-labelledby="activity-modal-title">
      <div class="activity-modal-header">
        <h2 class="activity-modal-title" id="activity-modal-title">
          <span class="material-symbols-outlined" aria-hidden="true">history</span> Actividad ${boardName ? `— ${escapeHtml(boardName)}` : ""}
        </h2>
        <button class="activity-close-btn" id="activity-close-btn" aria-label="Cerrar">&times;</button>
      </div>
      <div class="activity-tabs" role="tablist">
        <button class="activity-tab is-active" data-tab="activity" role="tab" aria-selected="true">
          Bitácora del tablero <span class="activity-badge" id="badge-activity">0</span>
        </button>
        <button class="activity-tab" data-tab="movements" role="tab" aria-selected="false">
          Movimientos entre columnas <span class="activity-badge" id="badge-movements">0</span>
        </button>
      </div>
      <div class="activity-modal-body" id="activity-modal-body">
        <p class="activity-loading">Cargando actividad y movimientos…</p>
      </div>
    </div>
  `;

  const close = () => {
    overlay.remove();
    document.removeEventListener("keydown", onKeyDown);
  };

  const onKeyDown = (e) => {
    if (e.key === "Escape") close();
  };

  overlay.addEventListener("click", (e) => {
    if (e.target === overlay) close();
  });
  overlay.querySelector("#activity-close-btn").addEventListener("click", close);
  document.addEventListener("keydown", onKeyDown);
  document.body.appendChild(overlay);

  const bodyEl = overlay.querySelector("#activity-modal-body");
  const badgeActivity = overlay.querySelector("#badge-activity");
  const badgeMovements = overlay.querySelector("#badge-movements");
  const tabs = overlay.querySelectorAll(".activity-tab");

  let activities = [];
  let movements = [];
  let currentTab = "activity";

  const renderActiveTab = () => {
    bodyEl.innerHTML =
      currentTab === "activity" ? renderActivityList(activities) : renderMovementsList(movements);
  };

  tabs.forEach((tab) => {
    tab.addEventListener("click", () => {
      currentTab = tab.dataset.tab;
      tabs.forEach((t) => {
        const active = t === tab;
        t.classList.toggle("is-active", active);
        t.setAttribute("aria-selected", String(active));
      });
      renderActiveTab();
    });
  });

  try {
    const [actRes, movRes] = await Promise.all([
      api.listBoardActivity(boardId),
      api.listBoardMovements(boardId),
    ]);
    activities = Array.isArray(actRes) ? actRes : [];
    movements = Array.isArray(movRes) ? movRes : [];

    badgeActivity.textContent = String(activities.length);
    badgeMovements.textContent = String(movements.length);
    renderActiveTab();
  } catch (err) {
    bodyEl.innerHTML = `<p class="activity-error">No se pudo cargar la actividad: ${escapeHtml(err.message)}</p>`;
  }
}

function initActivityButton() {
  const btn = document.getElementById("open-activity-btn");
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
          boardName = boards[0].board_name || boards[0].name || "";
        }
      } catch {
        // Se maneja abajo si sigue sin boardId
      }
    }

    if (!boardId) {
      alert("Selecciona un tablero primero para ver su actividad.");
      return;
    }

    openActivityModal(boardId, boardName);
  });
}

initActivityButton();