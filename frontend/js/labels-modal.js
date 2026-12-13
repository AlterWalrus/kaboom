import { safeHexColor } from "./card.js";
import { icon } from "./icons.js";

const DEFAULT_COLOR = "#888888";

function buildIconButton(name, title, handler) {
  const btn = document.createElement("button");
  btn.type = "button";
  btn.className = "icon-btn";
  btn.title = title;
  btn.setAttribute("aria-label", title);
  btn.appendChild(icon(name));
  btn.addEventListener("click", handler);
  return btn;
}

function buildColorInput(value) {
  const input = document.createElement("input");
  input.type = "color";
  input.className = "label-color-input";
  input.value = safeHexColor(value) || DEFAULT_COLOR;
  input.setAttribute("aria-label", "Color de la etiqueta");
  return input;
}

// Labels manager: lists the board labels with edit / delete and a form to add
// one. The callbacks return true on success; the owner calls render() again
// with the refreshed labels.
//   onCreate(name, color), onUpdate(label, { name, color }), onDelete(label)
export function createLabelsModal({ onCreate, onUpdate, onDelete }) {
  const backdrop = document.createElement("div");
  backdrop.className = "modal-backdrop";

  const box = document.createElement("div");
  box.className = "modal";

  const header = document.createElement("div");
  header.className = "modal-header";
  const h2 = document.createElement("h2");
  h2.textContent = "Etiquetas";
  const closeBtn = document.createElement("button");
  closeBtn.type = "button";
  closeBtn.className = "icon-btn";
  closeBtn.textContent = "✕";
  closeBtn.title = "Cerrar (Esc)";
  header.append(h2, closeBtn);

  const list = document.createElement("ul");
  list.className = "label-manager-list";

  const addForm = document.createElement("form");
  addForm.className = "label-manager-row label-manager-add";
  const addName = document.createElement("input");
  addName.type = "text";
  addName.maxLength = 50;
  addName.placeholder = "Nueva etiqueta…";
  addName.setAttribute("aria-label", "Nombre de la etiqueta");
  const addColor = buildColorInput(DEFAULT_COLOR);
  const addBtn = document.createElement("button");
  addBtn.type = "submit";
  addBtn.className = "btn btn-primary";
  addBtn.textContent = "Añadir";
  addForm.append(addColor, addName, addBtn);

  const errorBox = document.createElement("div");
  errorBox.className = "form-error";
  errorBox.hidden = true;

  box.append(header, list, errorBox, addForm);
  backdrop.appendChild(box);
  document.body.appendChild(backdrop);

  let labels = [];
  let editingId = null;

  function showError(message) {
    errorBox.textContent = message;
    errorBox.hidden = !message;
  }

  function buildViewRow(label) {
    const li = document.createElement("li");
    li.className = "label-manager-row";

    const swatch = document.createElement("span");
    swatch.className = "label-swatch";
    swatch.style.background = safeHexColor(label.color) || DEFAULT_COLOR;

    const name = document.createElement("span");
    name.className = "label-manager-name";
    name.textContent = label.name;

    li.append(
      swatch,
      name,
      buildIconButton("edit", `Editar ${label.name}`, () => {
        editingId = label.id;
        showError("");
        render(labels);
      }),
      buildIconButton("delete", `Eliminar ${label.name}`, () => onDelete(label))
    );
    return li;
  }

  function buildEditRow(label) {
    const li = document.createElement("li");
    li.className = "label-manager-row";

    const color = buildColorInput(label.color);
    const name = document.createElement("input");
    name.type = "text";
    name.maxLength = 50;
    name.value = label.name;
    name.setAttribute("aria-label", "Nombre de la etiqueta");

    async function save() {
      const value = name.value.trim();
      if (!value) {
        showError("El nombre de la etiqueta es obligatorio.");
        name.focus();
        return;
      }
      showError("");
      // Leave edit mode first: on success the owner re-renders the list while
      // this call is still pending. Restore it if the update failed.
      editingId = null;
      const ok = await onUpdate(label, { name: value, color: color.value });
      if (!ok) editingId = label.id;
    }

    name.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        save();
      }
    });

    li.append(
      color,
      name,
      buildIconButton("check", "Guardar", save),
      buildIconButton("close", "Cancelar", () => {
        editingId = null;
        showError("");
        render(labels);
      })
    );
    setTimeout(() => name.focus(), 0);
    return li;
  }

  function render(nextLabels) {
    labels = nextLabels || [];
    list.replaceChildren();
    if (labels.length === 0) {
      const empty = document.createElement("li");
      empty.className = "label-manager-empty";
      empty.textContent = "Este tablero aún no tiene etiquetas.";
      list.appendChild(empty);
      return;
    }
    labels.forEach((label) => {
      list.appendChild(label.id === editingId ? buildEditRow(label) : buildViewRow(label));
    });
  }

  function close() {
    backdrop.classList.remove("open");
    editingId = null;
  }

  closeBtn.addEventListener("click", close);
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) close();
  });

  addForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    const name = addName.value.trim();
    if (!name) {
      showError("El nombre de la etiqueta es obligatorio.");
      addName.focus();
      return;
    }
    showError("");
    addBtn.disabled = true;
    const ok = await onCreate(name, addColor.value);
    addBtn.disabled = false;
    if (ok) {
      addName.value = "";
      addColor.value = DEFAULT_COLOR;
      addName.focus();
    }
  });

  function open(currentLabels) {
    editingId = null;
    showError("");
    addName.value = "";
    addColor.value = DEFAULT_COLOR;
    render(currentLabels);
    backdrop.classList.add("open");
    setTimeout(() => addName.focus(), 20);
  }

  return { open, close, render, showError };
}
