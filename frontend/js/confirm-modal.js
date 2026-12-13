// Styled replacement for window.confirm. ask() resolves true on confirm,
// false on cancel, backdrop click or Esc (via close()).
export function createConfirmModal() {
  const backdrop = document.createElement("div");
  backdrop.className = "modal-backdrop modal-backdrop-top";

  const box = document.createElement("div");
  box.className = "modal";
  box.style.maxWidth = "380px";
  box.setAttribute("role", "alertdialog");

  const header = document.createElement("div");
  header.className = "modal-header";
  const h2 = document.createElement("h2");
  header.appendChild(h2);

  const message = document.createElement("p");
  message.className = "confirm-message";

  const actions = document.createElement("div");
  actions.className = "modal-actions";
  const cancelBtn = document.createElement("button");
  cancelBtn.type = "button";
  cancelBtn.className = "btn";
  cancelBtn.textContent = "Cancelar";
  const okBtn = document.createElement("button");
  okBtn.type = "button";
  okBtn.className = "btn btn-primary";
  actions.append(cancelBtn, okBtn);

  box.append(header, message, actions);
  backdrop.appendChild(box);
  document.body.appendChild(backdrop);

  let resolver = null;

  function settle(value) {
    backdrop.classList.remove("open");
    if (resolver) resolver(value);
    resolver = null;
  }

  okBtn.addEventListener("click", () => settle(true));
  cancelBtn.addEventListener("click", () => settle(false));
  backdrop.addEventListener("click", (e) => {
    if (e.target === backdrop) settle(false);
  });

  function ask({ title, text, confirmText = "Eliminar" }) {
    h2.textContent = title;
    message.textContent = text;
    okBtn.textContent = confirmText;
    backdrop.classList.add("open");
    setTimeout(() => cancelBtn.focus(), 20);
    return new Promise((resolve) => {
      resolver = resolve;
    });
  }

  return { ask, close: () => settle(false) };
}
