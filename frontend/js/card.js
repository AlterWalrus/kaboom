const HEX_COLOR_RE = /^#[0-9a-fA-F]{6}$/;

const PRIO_COLORS = {
  4: "var(--prio-high)",
  3: "var(--prio-high)",
  2: "var(--prio-mid)",
  1: "var(--prio-low)",
};

function safeHexColor(color) {
  return typeof color === "string" && HEX_COLOR_RE.test(color) ? color : null;
}

export function createCardElement(task, isDone) {
  const card = document.createElement("article");
  card.className = isDone ? "card is-done" : "card";
  card.dataset.taskId = String(task.id);

  const prioColor = safeHexColor(task.priority?.color) || PRIO_COLORS[task.priority?.level] || "var(--prio-low)";
  card.style.borderLeftColor = prioColor;

  const top = document.createElement("div");
  top.className = "card-top";

  const idEl = document.createElement("span");
  idEl.className = "card-id";
  idEl.textContent = `#${task.id}`;

  const metaTop = document.createElement("span");
  metaTop.className = "card-meta";
  if (task.priority?.priority_name) {
    metaTop.textContent = task.priority.priority_name.toUpperCase();
  }

  top.append(idEl, metaTop);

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
  assignee.className = "card-meta";
  assignee.textContent = task.assignee?.user_name ? `@${task.assignee.user_name}` : "";

  footer.append(tagsWrap, assignee);
  card.append(top, title, footer);

  return card;
}
