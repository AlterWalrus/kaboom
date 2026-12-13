import { buildVuMeter, getWipState } from "./wip.js";
import { createCardElement } from "./card.js";
import { icon } from "./icons.js";

function groupTasksByStage(tasks) {
  const map = new Map();
  (tasks || []).forEach((task) => {
    const list = map.get(task.stage_id) || [];
    list.push(task);
    map.set(task.stage_id, list);
  });
  return map;
}

function buildCollapsedRail(stage, wip) {
  const rail = document.createElement("div");
  rail.className = "collapsed-rail";
  rail.title = `Expandir ${stage.stage_name}`;

  const badge = document.createElement("span");
  badge.className = `wip-badge ${wip.cls}`;
  badge.textContent = wip.text;

  const title = document.createElement("span");
  title.className = "collapsed-title";
  title.textContent = stage.stage_name;

  rail.append(badge, title);
  return rail;
}

function matchesSearch(task, query) {
  if (!query) return true;
  if (`#${task.id}`.includes(query) || String(task.id).includes(query)) return true;
  if (task.title.toLowerCase().includes(query)) return true;
  if (task.assignee?.user_name?.toLowerCase().includes(query)) return true;
  return (task.labels || []).some((l) => l.name.toLowerCase().includes(query));
}

function buildIconButton(name, title, handler) {
  const btn = document.createElement("button");
  btn.className = "icon-btn";
  btn.type = "button";
  btn.title = title;
  btn.setAttribute("aria-label", title);
  btn.appendChild(icon(name));
  btn.addEventListener("click", (e) => {
    e.stopPropagation();
    handler();
  });
  return btn;
}

// handlers: { onCollapse, onQuickAdd, onEditWip, onDelete, onMoveLeft, onMoveRight }.
// onMoveLeft / onMoveRight are null at the ends of the board (button hidden).
function buildColumnHeader(stage, count, wip, handlers) {
  const { onCollapse, onQuickAdd, onEditWip, onDelete, onMoveLeft, onMoveRight } = handlers;
  const header = document.createElement("div");
  header.className = "column-header";

  const row = document.createElement("div");
  row.className = "column-title-row";

  const left = document.createElement("div");
  left.className = "column-title-left";

  const led = document.createElement("span");
  led.className = `led ${wip.cls}`;

  const title = document.createElement("span");
  title.className = "column-title";
  title.textContent = stage.stage_name;

  left.append(led, title);

  const actions = document.createElement("div");
  actions.className = "column-header-actions";

  const badge = document.createElement("span");
  badge.className = `wip-badge ${wip.cls} editable`;
  badge.title = "Clic para ajustar límite WIP";
  badge.textContent = wip.text;
  badge.addEventListener("click", (e) => {
    e.stopPropagation();
    if (onEditWip) onEditWip(stage);
  });
  actions.appendChild(badge);

  const addBtn = document.createElement("button");
  addBtn.className = "icon-btn";
  addBtn.type = "button";
  addBtn.title = `Nueva tarjeta en ${stage.stage_name}`;
  addBtn.textContent = "+";
  addBtn.addEventListener("click", (e) => {
    e.stopPropagation();
    onQuickAdd();
  });
  actions.appendChild(addBtn);

  if (onMoveLeft) {
    actions.appendChild(buildIconButton("chevron_left", `Mover ${stage.stage_name} a la izquierda`, onMoveLeft));
  }
  if (onMoveRight) {
    actions.appendChild(buildIconButton("chevron_right", `Mover ${stage.stage_name} a la derecha`, onMoveRight));
  }
  actions.appendChild(buildIconButton("delete", `Eliminar ${stage.stage_name}`, onDelete));

  const btn = document.createElement("button");
  btn.className = "icon-btn";
  btn.type = "button";
  btn.title = `Colapsar ${stage.stage_name}`;
  btn.textContent = "‹";
  btn.addEventListener("click", (e) => {
    e.stopPropagation();
    onCollapse();
  });
  actions.appendChild(btn);

  row.append(left, actions);
  header.appendChild(row);

  const vu = buildVuMeter(count, stage.wip_limit, wip.cls);
  if (vu) header.appendChild(vu);

  return header;
}

function clearDragHighlights(container) {
  container.querySelectorAll(".column").forEach((col) => {
    col.classList.remove("drag-ok", "drag-blocked");
  });
}

function buildAddColumnButton(onCreateStage) {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "add-column";
  btn.append(icon("add"), " Columna");
  btn.title = "Añadir columna al final";
  btn.addEventListener("click", onCreateStage);
  return btn;
}

export function renderBoardView(container, board, collapsedIds, searchQuery, stageEntryMap, callbacks) {
  const { onToggleCollapse, onMoveTask, onOpenCreate, onSelectTask, onEditWip, onCreateStage, onDeleteStage, onMoveStage, getUserEmail } =
    callbacks;
  container.replaceChildren();
  const query = (searchQuery || "").trim().toLowerCase();

  const stages = [...(board.stages || [])].sort((a, b) => a.position - b.position);
  if (stages.length === 0) {
    const empty = document.createElement("section");
    empty.className = "empty-state";
    const h2 = document.createElement("h2");
    h2.textContent = board.board_name;
    const p = document.createElement("p");
    p.textContent = "Este tablero aún no tiene columnas configuradas.";
    empty.append(h2, p, buildAddColumnButton(onCreateStage));
    container.appendChild(empty);
    return;
  }

  let draggedTask = null;
  const maxPos = stages[stages.length - 1].position;
  const tasksByStage = groupTasksByStage(board.tasks);

  stages.forEach((stage, idx) => {
    const stageTasks = (tasksByStage.get(stage.id) || []).sort((a, b) => a.position - b.position);
    const visibleTasks = stageTasks.filter((t) => matchesSearch(t, query));
    const wip = getWipState(stageTasks.length, stage.wip_limit);
    const isCollapsed = collapsedIds.has(stage.id);
    const isDone = stage.position === maxPos && stages.length > 1;
    const isActiveStage = stage.position > 0 && !isDone;
    const nextStage = stages[idx + 1] || null;

    const col = document.createElement("section");
    col.className = isCollapsed ? "column collapsed" : "column";
    col.dataset.stageId = String(stage.id);

    const rail = buildCollapsedRail(stage, wip);
    const header = buildColumnHeader(stage, stageTasks.length, wip, {
      onCollapse: () => onToggleCollapse(stage.id),
      onQuickAdd: () => onOpenCreate(stage.id),
      onEditWip,
      onDelete: () => onDeleteStage(stage),
      onMoveLeft: idx > 0 ? () => onMoveStage(stage.id, -1) : null,
      onMoveRight: idx < stages.length - 1 ? () => onMoveStage(stage.id, 1) : null,
    });

    const body = document.createElement("div");
    body.className = "column-body";

    visibleTasks.forEach((task) => {
      body.appendChild(
        createCardElement(task, {
          isDone,
          isActiveStage,
          enteredAt: stageEntryMap?.get(task.id),
          nextStage,
          assigneeEmail: getUserEmail?.(task.assignee?.id),
          onMove: onMoveTask,
          onSelect: onSelectTask,
          onDragStart: (t) => { draggedTask = t; },
          onDragEnd: () => {
            draggedTask = null;
            clearDragHighlights(container);
          },
        })
      );
    });

    if (isCollapsed) {
      col.addEventListener("click", () => onToggleCollapse(stage.id));
    }

    col.addEventListener("dragover", (e) => {
      e.preventDefault();
      if (!draggedTask || draggedTask.stage_id === stage.id) return;
      const isFull = stage.wip_limit > 0 && stageTasks.length >= stage.wip_limit;
      col.classList.toggle("drag-blocked", isFull);
      col.classList.toggle("drag-ok", !isFull);
    });

    col.addEventListener("dragleave", () => {
      col.classList.remove("drag-ok", "drag-blocked");
    });

    col.addEventListener("drop", (e) => {
      e.preventDefault();
      clearDragHighlights(container);
      const taskId = draggedTask?.id || Number(e.dataTransfer?.getData("text/plain"));
      if (!taskId) return;
      if (draggedTask && draggedTask.stage_id === stage.id) return;
      onMoveTask(taskId, stage.id);
    });

    col.append(rail, header, body);
    container.appendChild(col);
  });

  container.appendChild(buildAddColumnButton(onCreateStage));
}
