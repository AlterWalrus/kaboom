function createFormField(id, labelText, control) {
  const wrap = document.createElement("div");
  wrap.className = "field";

  const label = document.createElement("label");
  label.htmlFor = id;
  label.textContent = labelText;

  control.id = id;
  wrap.append(label, control);
  return wrap;
}

export function createTaskModal(onSubmitTask) {
  const backdrop = document.createElement("div");
  backdrop.className = "modal-backdrop";

  const form = document.createElement("form");
  form.className = "modal";

  const header = document.createElement("div");
  header.className = "modal-header";
  const h2 = document.createElement("h2");
  h2.textContent = "Nueva tarjeta";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "icon-btn";
  closeBtn.textContent = "✕";
  closeBtn.title = "Cerrar (Esc)";
  header.append(h2, closeBtn);

  const titleInput = document.createElement("input");
  titleInput.type = "text";
  titleInput.required = true;
  titleInput.maxLength = 200;
  titleInput.placeholder = "Ej. Implementar validación WIP";

  const descInput = document.createElement("textarea");
  descInput.rows = 3;
  descInput.placeholder = "Descripción opcional…";

  const stageSelect = document.createElement("select");
  const prioSelect = document.createElement("select");

  const labelsWrap = document.createElement("div");
  labelsWrap.className = "label-picker";
  const labelsField = createFormField("new-labels", "Etiquetas", labelsWrap);

  const actions = document.createElement("div");
  actions.className = "modal-actions";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "btn";
  cancelBtn.textContent = "Cancelar";
  const submitBtn = document.createElement("button");
  submitBtn.type = "submit";
  submitBtn.className = "btn btn-primary";
  submitBtn.textContent = "Crear tarjeta";
  actions.append(cancelBtn, submitBtn);

  form.append(
    header,
    createFormField("new-title", "Título", titleInput),
    createFormField("new-desc", "Descripción", descInput),
    createFormField("new-stage", "Columna", stageSelect),
    createFormField("new-prio", "Prioridad", prioSelect),
    labelsField,
    actions
  );

  backdrop.appendChild(form);
  document.body.appendChild(backdrop);

  const selectedLabelIds = new Set();

  function close() {
    backdrop.classList.remove("open");
  }

  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const title = titleInput.value.trim();
    if (!title) return;

    submitBtn.disabled = true;
    const stageId = Number(stageSelect.value);
    const payload = {
      title,
      description: descInput.value.trim(),
      priority_id: Number(prioSelect.value),
      label_ids: [...selectedLabelIds],
    };

    const ok = await onSubmitTask(stageId, payload);
    submitBtn.disabled = false;
    if (ok) {
      form.reset();
      selectedLabelIds.clear();
      close();
    }
  });

  function open({ stages, priorities, labels, defaultStageId }) {
    stageSelect.replaceChildren();
    [...stages]
      .sort((a, b) => a.position - b.position)
      .forEach((s) => {
        const opt = document.createElement("option");
        opt.value = String(s.id);
        opt.textContent = s.wip_limit > 0 ? `${s.stage_name} (límite ${s.wip_limit})` : s.stage_name;
        stageSelect.appendChild(opt);
      });
    if (defaultStageId) stageSelect.value = String(defaultStageId);

    prioSelect.replaceChildren();
    priorities.forEach((p) => {
      const opt = document.createElement("option");
      opt.value = String(p.id);
      opt.textContent = p.priority_name;
      if (p.level === 2) opt.selected = true;
      prioSelect.appendChild(opt);
    });

    selectedLabelIds.clear();
    labelsWrap.replaceChildren();
    if (labels && labels.length > 0) {
      labelsField.hidden = false;
      labels.forEach((lbl) => {
        const chip = document.createElement("button");
        chip.type = "button";
        chip.className = "label-chip";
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

    backdrop.classList.add("open");
    setTimeout(() => titleInput.focus(), 20);
  }

  return { open, close };
}
