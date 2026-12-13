import { createAvatar } from "./gravatar.js";
import { icon } from "./icons.js";

const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/;

const PRIO_COLORS = {
  4: "var(--prio-high)",
  3: "var(--prio-high)",
  2: "var(--prio-mid)",
  1: "var(--prio-low)",
};

export function safeHexColor(color) {
  return typeof color === "string" && HEX_COLOR_RE.test(color) ? color : null;
}

function getAgingInfo(task, isActiveStage, enteredAt) {
  if (!isActiveStage) return null;
  const ref = enteredAt || task.updated_at || task.created_at;
  if (!ref) return null;
  const ms = Math.max(0, Date.now() - new Date(ref).getTime());
  if (Number.isNaN(ms)) return null;

  const mins = Math.floor(ms / 60000);
  if (mins < 60) {
    return { label: mins < 1 ? "<1m" : `${mins}m`, cls: "" };
  }
  const hours = Math.floor(mins / 60);
  const label = hours < 24 ? `${hours}h` : `${Math.floor(hours / 24)}d ${hours % 24}h`;
  const cls = hours >= 48 ? "aging-crit" : hours >= 24 ? "aging-warn" : "";
  return { label, cls };
}

export function createCardElement(
  task,
  { isDone, isActiveStage, enteredAt, nextStage, assigneeEmail, onMove, onSelect, onDragStart, onDragEnd }
) {
  const card = document.createElement("article");
  card.className = isDone ? "card is-done" : "card";
  card.draggable = true;
  card.dataset.taskId = String(task.id);

  const prioColor = safeHexColor(task.priority?.color) || PRIO_COLORS[task.priority?.level] || "var(--prio-low)";
  card.style.borderLeftColor = prioColor;

  const top = document.createElement("div");
  top.className = "card-top";

  const idEl = document.createElement("span");
  idEl.className = "card-id";
  idEl.textContent = `#${task.id}`;

  const topRight = document.createElement("div");
  topRight.className = "card-top-right";

  const aging = getAgingInfo(task, isActiveStage, enteredAt);
  if (aging) {
    const pill = document.createElement("span");
    pill.className = `cycle-pill ${aging.cls}`.trim();
    pill.title = "Tiempo en etapa actual";
    pill.append(icon("timer"), ` ${aging.label}`);
    topRight.appendChild(pill);
  }

  if (task.priority?.priority_name) {
    const prioEl = document.createElement("span");
    prioEl.className = "card-meta";
    prioEl.textContent = task.priority.priority_name.toUpperCase();
    topRight.appendChild(prioEl);
  }

  if (nextStage && onMove) {
    const moveBtn = document.createElement("button");
    moveBtn.type = "button";
    moveBtn.className = "quick-move";
    moveBtn.title = `Mover a ${nextStage.stage_name}`;
    moveBtn.textContent = "→";
    moveBtn.addEventListener("click", (e) => {
      e.stopPropagation();
      onMove(task.id, nextStage.id);
    });
    topRight.appendChild(moveBtn);
  }

  top.append(idEl, topRight);

  const title = document.createElement("div");
  title.className = "card-title";
  title.textContent = task.title;

  const footer = document.createElement("div");
  footer.className = "card-footer";

  const tagsWrap = document.createElement("div");
  tagsWrap.className = "card-tags";
  const labels = Array.isArray(task.labels) ? task.labels : [];
  labels.forEach((label) => {
    const tag = document.createElement("span");
    tag.className = "tag";
    tag.textContent = label.name;
    const hex = safeHexColor(label.color);
    if (hex) {
      tag.style.color = hex;
      tag.style.background = `color-mix(in srgb, ${hex} 15%, transparent)`;
    }
    tagsWrap.appendChild(tag);
  });

  const assignee = document.createElement("span");
  assignee.className = "card-meta card-assignee";
  if (task.assignee?.user_name) {
    // The task only carries {id, user_name}; the email comes from GET /users.
    if (assigneeEmail) assignee.appendChild(createAvatar(assigneeEmail, 16, task.assignee.user_name));
    assignee.append(`@${task.assignee.user_name}`);
  }

  footer.append(tagsWrap, assignee);
  card.append(top, title, footer);

  if (onSelect) {
    card.addEventListener("click", () => onSelect(task));
  }

  card.addEventListener("dragstart", (e) => {
    card.classList.add("dragging");
    if (e.dataTransfer) {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", String(task.id));
    }
    if (onDragStart) onDragStart(task);
  });

  card.addEventListener("dragend", () => {
    card.classList.remove("dragging");
    if (onDragEnd) onDragEnd();
  });

  return card;
}
