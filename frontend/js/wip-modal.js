export function createWipModal(onSaveWip) {
  const backdrop = document.createElement("div");
  backdrop.className = "modal-backdrop";

  const form = document.createElement("form");
  form.className = "modal";
  form.style.maxWidth = "340px";

  const header = document.createElement("div");
  header.className = "modal-header";
  const h2 = document.createElement("h2");
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "icon-btn";
  closeBtn.textContent = "✕";
  header.append(h2, closeBtn);

  const field = document.createElement("div");
  field.className = "field";
  const label = document.createElement("label");
  label.htmlFor = "wip-limit-input";
  label.textContent = "Límite WIP (0 = ilimitado)";
  const input = document.createElement("input");
  input.id = "wip-limit-input";
  input.type = "number";
  input.min = "0";
  input.max = "999";
  input.required = true;
  field.append(label, input);

  const actions = document.createElement("div");
  actions.className = "modal-actions";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "btn";
  cancelBtn.textContent = "Cancelar";
  const saveBtn = document.createElement("button");
  saveBtn.type = "submit";
  saveBtn.className = "btn btn-primary";
  saveBtn.textContent = "Guardar";
  actions.append(cancelBtn, saveBtn);

  form.append(header, field, actions);
  backdrop.appendChild(form);
  document.body.appendChild(backdrop);

  let currentStage = null;

  function close() {
    backdrop.classList.remove("open");
    currentStage = null;
  }

  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!currentStage) return;
    saveBtn.disabled = true;
    const ok = await onSaveWip(currentStage.id, Number(input.value));
    saveBtn.disabled = false;
    if (ok) close();
  });

  function open(stage) {
    currentStage = stage;
    h2.textContent = `Límite WIP · ${stage.stage_name}`;
    input.value = String(stage.wip_limit ?? 0);
    backdrop.classList.add("open");
    setTimeout(() => input.focus(), 20);
  }

  return { open, close };
}
