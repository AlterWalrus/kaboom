import { api, setToken } from "./api.js";
import { showToast } from "./toast.js";

// TODO: Reemplazar este módulo temporal por la vista completa de Login/Registro.
export function renderAuthStub(container, onAuthenticated) {
  container.replaceChildren();

  const form = document.createElement("form");
  form.className = "empty-state";

  const title = document.createElement("h2");
  title.textContent = "Login temporal (Mock)";

  const desc = document.createElement("p");
  desc.textContent =
    "Acceso temporal para probar el tablero contra la API. Sustituir por el módulo completo de Login/Registro.";

  const emailField = createField("stub-email", "Correo", "email", "usuario@kaboom.local");
  const passField = createField("stub-pass", "Contraseña", "password", "••••••••");

  const btn = document.createElement("button");
  btn.type = "submit";
  btn.className = "btn btn-primary";
  btn.textContent = "Entrar";

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    btn.disabled = true;
    try {
      const res = await api.login(emailField.input.value.trim(), passField.input.value);
      setToken(res.token);
      onAuthenticated();
    } catch (err) {
      showToast("Error de acceso", err.status === 401 ? "Credenciales inválidas." : err.message);
      btn.disabled = false;
    }
  });

  form.append(title, desc, emailField.wrap, passField.wrap, btn);
  container.appendChild(form);
}

function createField(id, labelText, type, placeholder) {
  const wrap = document.createElement("div");
  wrap.className = "field";

  const label = document.createElement("label");
  label.htmlFor = id;
  label.textContent = labelText;

  const input = document.createElement("input");
  input.id = id;
  input.type = type;
  input.required = true;
  input.placeholder = placeholder;

  wrap.append(label, input);
  return { wrap, input };
}
