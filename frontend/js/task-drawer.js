function createField(id, labelText, control) {
  const wrap = document.createElement("div");
  wrap.className = "field";

  const label = document.createElement("label");
  label.htmlFor = id;
  label.textContent = labelText;

  control.id = id;
  wrap.append(label, control);
  return wrap;
}

function formatDateShort(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleDateString("es-MX", { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" });
}

export function createTaskDrawer({ onSave, onDelete }) {
  const backdrop = document.createElement("div");
  backdrop.className = "drawer-backdrop";

  const form = document.createElement("form");
  form.className = "drawer";

  const header = document.createElement("div");
  header.className = "drawer-header";
  const idBadge = document.createElement("span");
  idBadge.className = "card-id";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "icon-btn";
  closeBtn.textContent = "✕";
  closeBtn.title = "Cerrar (Esc)";
  header.append(idBadge, closeBtn);

  const titleInput = document.createElement("input");
  titleInput.type = "text";
  titleInput.required = true;
  titleInput.maxLength = 200;

  const descInput = document.createElement("textarea");
  descInput.rows = 3;
  descInput.placeholder = "Sin descripción…";

  const stageSelect = document.createElement("select");
  const prioSelect = document.createElement("select");
  const assigneeSelect = document.createElement("select");

  const labelsWrap = document.createElement("div");
  labelsWrap.className = "label-picker";
  const labelsField = createField("d-labels", "Etiquetas", labelsWrap);

  const historyList = document.createElement("ul");
  historyList.className = "movements-list";
  const historyField = createField("d-history", "Historial de movimientos", historyList);

  const footer = document.createElement("div");
  footer.className = "drawer-footer";

  const deleteBtn = document.createElement("button");
  deleteBtn.type = "button";
  deleteBtn.className = "btn btn-danger";
  deleteBtn.textContent = "Eliminar";
  const saveBtn = document.createElement("button");
  saveBtn.type = "submit";
  saveBtn.className = "btn btn-primary";
  saveBtn.textContent = "Guardar";

  const confirmBar = document.createElement("div");
  confirmBar.className = "confirm-bar";
  confirmBar.hidden = true;
  const confirmText = document.createElement("span");
  const confirmActions = document.createElement("div");
  confirmActions.className = "confirm-actions";
  const cancelDelBtn = document.createElement("button");
  cancelDelBtn.type = "button";
  cancelDelBtn.className = "btn";
  cancelDelBtn.textContent = "No";
  const confirmDelBtn = document.createElement("button");
  confirmDelBtn.type = "button";
  confirmDelBtn.className = "btn btn-danger-solid";
  confirmDelBtn.textContent = "Sí, eliminar";
  confirmActions.append(cancelDelBtn, confirmDelBtn);
  confirmBar.append(confirmText, confirmActions);

  footer.append(deleteBtn, saveBtn, confirmBar);

  form.append(
    header,
    createField("d-title", "Título", titleInput),
    createField("d-desc", "Descripción", descInput),
    createField("d-stage", "Columna", stageSelect),
    createField("d-prio", "Prioridad", prioSelect),
    createField("d-assignee", "Asignado a", assigneeSelect),
    labelsField,
    historyField,
    footer
  );

  backdrop.appendChild(form);
  document.body.appendChild(backdrop);

  let currentTask = null;
  const selectedLabelIds = new Set();

  function setConfirmMode(active) {
    deleteBtn.hidden = active;
    saveBtn.hidden = active;
    confirmBar.hidden = !active;
    if (active && currentTask) {
      confirmText.textContent = `¿Eliminar #${currentTask.id}?`;
    }
  }

  function close() {
    backdrop.classList.remove("open");
    setConfirmMode(false);
    currentTask = null;
  }

  closeBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });

  deleteBtn.addEventListener("click", () => setConfirmMode(true));
  cancelDelBtn.addEventListener("click", () => setConfirmMode(false));

  confirmDelBtn.addEventListener("click", async () => {
    if (!currentTask) return;
    confirmDelBtn.disabled = true;
    const ok = await onDelete(currentTask.id);
    confirmDelBtn.disabled = false;
    if (ok) close();
  });

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!currentTask) return;
    const title = titleInput.value.trim();
    if (!title) return;

    saveBtn.disabled = true;
    const ok = await onSave(currentTask, {
      title,
      description: descInput.value.trim(),
      targetStageId: Number(stageSelect.value),
      priority_id: Number(prioSelect.value),
      assignee_id: assigneeSelect.value ? Number(assigneeSelect.value) : null,
      label_ids: [...selectedLabelIds],
    });
    saveBtn.disabled = false;
    if (ok) close();
  });

  function renderMovements(movements) {
    historyList.replaceChildren();
    if (!movements || movements.length === 0) {
      const li = document.createElement("li");
      li.className = "movement-item";
      li.textContent = "Sin movimientos registrados.";
      historyList.appendChild(li);
      return;
    }

    movements.forEach((m) => {
      const li = document.createElement("li");
      li.className = "movement-item";

      const txt = document.createElement("span");
      const from = m.from_stage?.stage_name || "Inicio";
      const to = m.to_stage?.stage_name || "";
      const actor = m.user?.user_name ? ` (@${m.user.user_name})` : "";
      txt.textContent = `${from} → ${to}${actor}`;

      const time = document.createElement("span");
      time.className = "movement-time";
      time.textContent = formatDateShort(m.moved_at);

      li.append(txt, time);
      historyList.appendChild(li);
    });
  }

  function open({ task, stages, priorities, users, labels, movementsPromise }) {
    currentTask = task;
    setConfirmMode(false);
    idBadge.textContent = `#${task.id}`;
    titleInput.value = task.title;
    descInput.value = task.description || "";

    stageSelect.replaceChildren();
    [...stages].sort((a, b) => a.position - b.position).forEach((s) => {
      const opt = document.createElement("option");
      opt.value = String(s.id);
      opt.textContent = s.wip_limit > 0 ? `${s.stage_name} (límite ${s.wip_limit})` : s.stage_name;
      stageSelect.appendChild(opt);
    });
    stageSelect.value = String(task.stage_id);

    prioSelect.replaceChildren();
    priorities.forEach((p) => {
      const opt = document.createElement("option");
      opt.value = String(p.id);
      opt.textContent = p.priority_name;
      prioSelect.appendChild(opt);
    });
    if (task.priority?.id) prioSelect.value = String(task.priority.id);

    assigneeSelect.replaceChildren();
    const emptyOpt = document.createElement("option");
    emptyOpt.value = "";
    emptyOpt.textContent = "Sin asignar";
    assigneeSelect.appendChild(emptyOpt);
    users.forEach((u) => {
      const opt = document.createElement("option");
      opt.value = String(u.id);
      opt.textContent = `@${u.user_name}`;
      assigneeSelect.appendChild(opt);
    });
    assigneeSelect.value = task.assignee?.id ? String(task.assignee.id) : "";

    selectedLabelIds.clear();
    (task.labels || []).forEach((l) => selectedLabelIds.add(l.id));
    labelsWrap.replaceChildren();
    if (labels && labels.length > 0) {
      labelsField.hidden = false;
      labels.forEach((lbl) => {
        const chip = document.createElement("button");
        chip.type = "button";
        chip.className = selectedLabelIds.has(lbl.id) ? "label-chip selected" : "label-chip";
        chip.textContent = lbl.name;
        chip.addEventListener("click", () => {
          if (selectedLabelIds.has(lbl.id)) {
            selectedLabelIds.delete(lbl.id);
            chip.classList.remove("selected");
          } else {
            selectedLabelIds.add(lbl.id);
            chip.classList.add("selected");
          }
        });
        labelsWrap.appendChild(chip);
      });
    } else {
      labelsField.hidden = true;
    }

    renderMovements([]);
    backdrop.classList.add("open");
    movementsPromise.then((list) => {
      if (currentTask?.id === task.id) renderMovements(list);
    }).catch(() => {});
  }

  return { open, close };
}
