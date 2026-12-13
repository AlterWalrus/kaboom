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

// Modal to create (POST /boards) or edit (PUT /boards/{id}) a board. A new board
// is empty on purpose: the stages are created afterwards in the board itself.
// open() creates; open(board) edits. The submit callback receives the board
// being edited as third argument (null when creating).
export function createBoardModal(onSubmitBoard) {
  const backdrop = document.createElement("div");
  backdrop.className = "modal-backdrop";

  const form = document.createElement("form");
  form.className = "modal";
  form.noValidate = true;

  const header = document.createElement("div");
  header.className = "modal-header";
  const h2 = document.createElement("h2");
  h2.textContent = "Nuevo tablero";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "icon-btn";
  closeBtn.textContent = "✕";
  closeBtn.title = "Cerrar (Esc)";
  header.append(h2, closeBtn);

  const nameInput = document.createElement("input");
  nameInput.type = "text";
  nameInput.maxLength = 160;
  nameInput.placeholder = "Ej. Sprint 1";

  const descInput = document.createElement("textarea");
  descInput.rows = 3;
  descInput.maxLength = 2000;
  descInput.placeholder = "Descripción opcional…";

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
  submitBtn.textContent = "Crear tablero";
  actions.append(cancelBtn, submitBtn);

  form.append(
    header,
    createFormField("board-name", "Nombre", nameInput),
    createFormField("board-desc", "Descripción", descInput),
    errorBox,
    actions
  );

  backdrop.appendChild(form);
  document.body.appendChild(backdrop);

  let editing = null;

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
    const name = nameInput.value.trim();
    if (!name) {
      errorBox.textContent = "El nombre del tablero es obligatorio.";
      errorBox.hidden = false;
      nameInput.focus();
      return;
    }

    submitBtn.disabled = true;
    errorBox.hidden = true;
    const ok = await onSubmitBoard(name, descInput.value.trim(), editing);
    submitBtn.disabled = false;
    if (ok) {
      form.reset();
      close();
    }
  });

  function open(board = null) {
    editing = board;
    form.reset();
    h2.textContent = board ? "Editar tablero" : "Nuevo tablero";
    submitBtn.textContent = board ? "Guardar cambios" : "Crear tablero";
    if (board) {
      nameInput.value = board.board_name;
      descInput.value = board.description || "";
    }
    errorBox.hidden = true;
    backdrop.classList.add("open");
    setTimeout(() => nameInput.focus(), 20);
  }

  return { open, close };
}
