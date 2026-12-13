// Modal to create a stage (POST /boards/{id}/stages). The stage is appended
// at the end of the board; wip_limit 0 means unlimited.
export function createStageModal(onSubmitStage) {
  const backdrop = document.createElement("div");
  backdrop.className = "modal-backdrop";

  const form = document.createElement("form");
  form.className = "modal";
  form.noValidate = true;
  form.style.maxWidth = "360px";

  const header = document.createElement("div");
  header.className = "modal-header";
  const h2 = document.createElement("h2");
  h2.textContent = "Nueva columna";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "icon-btn";
  closeBtn.textContent = "✕";
  closeBtn.title = "Cerrar (Esc)";
  header.append(h2, closeBtn);

  const nameField = document.createElement("div");
  nameField.className = "field";
  const nameLabel = document.createElement("label");
  nameLabel.htmlFor = "stage-name-input";
  nameLabel.textContent = "Nombre";
  const nameInput = document.createElement("input");
  nameInput.id = "stage-name-input";
  nameInput.type = "text";
  nameInput.maxLength = 100;
  nameInput.placeholder = "Ej. En progreso";
  nameField.append(nameLabel, nameInput);

  const wipField = document.createElement("div");
  wipField.className = "field";
  const wipLabel = document.createElement("label");
  wipLabel.htmlFor = "stage-wip-input";
  wipLabel.textContent = "Límite WIP (0 = ilimitado)";
  const wipInput = document.createElement("input");
  wipInput.id = "stage-wip-input";
  wipInput.type = "number";
  wipInput.min = "0";
  wipInput.max = "999";
  wipField.append(wipLabel, wipInput);

  const errorBox = document.createElement("div");
  errorBox.className = "form-error";
  errorBox.hidden = true;

  const actions = document.createElement("div");
  actions.className = "modal-actions";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "btn";
  cancelBtn.textContent = "Cancelar";
  const submitBtn = document.createElement("button");
  submitBtn.type = "submit";
  submitBtn.className = "btn btn-primary";
  submitBtn.textContent = "Crear columna";
  actions.append(cancelBtn, submitBtn);

  form.append(header, nameField, wipField, errorBox, actions);
  backdrop.appendChild(form);
  document.body.appendChild(backdrop);

  function close() {
    backdrop.classList.remove("open");
  }

  closeBtn.addEventListener("click", close);
  cancelBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });

  function showError(message) {
    errorBox.textContent = message;
    errorBox.hidden = false;
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = nameInput.value.trim();
    const wip = Number(wipInput.value);
    if (!name) {
      showError("El nombre de la columna es obligatorio.");
      nameInput.focus();
      return;
    }
    if (!Number.isInteger(wip) || wip < 0) {
      showError("El límite WIP debe ser un entero mayor o igual a 0.");
      wipInput.focus();
      return;
    }

    submitBtn.disabled = true;
    errorBox.hidden = true;
    const ok = await onSubmitStage(name, wip);
    submitBtn.disabled = false;
    if (ok) close();
  });

  function open() {
    form.reset();
    wipInput.value = "0";
    errorBox.hidden = true;
    backdrop.classList.add("open");
    setTimeout(() => nameInput.focus(), 20);
  }

  return { open, close };
}
