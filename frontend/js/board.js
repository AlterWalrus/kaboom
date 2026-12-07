import { buildVuMeter, getWipState } from "./wip.js";
import { createCardElement } from "./card.js";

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

function buildColumnHeader(stage, count, wip, collapsible, onCollapse) {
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
  badge.className = `wip-badge ${wip.cls}`;
  badge.textContent = wip.text;
  actions.appendChild(badge);

  if (collapsible) {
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
  }

  row.append(left, actions);
  header.appendChild(row);

  const vu = buildVuMeter(count, stage.wip_limit, wip.cls);
  if (vu) header.appendChild(vu);

  return header;
}

export function renderBoardView(container, board, collapsedIds, onToggleCollapse) {
  container.replaceChildren();

  const stages = [...(board.stages || [])].sort((a, b) => a.position - b.position);
  if (stages.length === 0) {
    const empty = document.createElement("section");
    empty.className = "empty-state";
    const h2 = document.createElement("h2");
    h2.textContent = board.board_name;
    const p = document.createElement("p");
    p.textContent = "Este tablero aún no tiene columnas configuradas.";
    empty.append(h2, p);
    container.appendChild(empty);
    return;
  }

  const maxPos = stages[stages.length - 1].position;
  const tasksByStage = groupTasksByStage(board.tasks);

  stages.forEach((stage) => {
    const stageTasks = (tasksByStage.get(stage.id) || []).sort((a, b) => a.position - b.position);
    const wip = getWipState(stageTasks.length, stage.wip_limit);
    const collapsible = true;
    const isCollapsed = collapsedIds.has(stage.id);
    const isDone = stage.position === maxPos && stages.length > 1;

    const col = document.createElement("section");
    col.className = isCollapsed ? "column collapsed" : "column";
    col.dataset.stageId = String(stage.id);

    const rail = buildCollapsedRail(stage, wip);
    const header = buildColumnHeader(stage, stageTasks.length, wip, collapsible, () => {
      onToggleCollapse(stage.id);
    });

    const body = document.createElement("div");
    body.className = "column-body";
    stageTasks.forEach((task) => body.appendChild(createCardElement(task, isDone)));

    if (isCollapsed) {
      col.addEventListener("click", () => onToggleCollapse(stage.id));
    }

    col.append(rail, header, body);
    container.appendChild(col);
  });
}
