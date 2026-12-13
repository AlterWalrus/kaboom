import { api, setToken } from "./api.js";
import { icon } from "./icons.js";
import { showToast } from "./toast.js";

// Full Login / Register view. Follows docs/frontend-design.md §4.1.
// Both forms use noValidate so validation is done here with Spanish messages
// instead of the browser's native (often English) bubbles.
export function renderAuth(container, onAuthenticated, notice = null) {
  container.replaceChildren();

  const screen = document.createElement("div");
  screen.className = "auth-screen";

  const card = document.createElement("div");
  card.className = "auth-card";

  const header = document.createElement("header");
  header.className = "auth-header";
  const brand = document.createElement("h1");
  brand.className = "auth-brand";
  brand.append(icon("bolt"), " KABOOM");
  const sub = document.createElement("p");
  sub.className = "auth-sub";
  sub.textContent = "Control de flujo kanban";
  header.append(brand, sub);

  const tabs = document.createElement("div");
  tabs.className = "auth-tabs";
  const loginTab = createTab("Iniciar sesión", true);
  const registerTab = createTab("Crear cuenta", false);
  tabs.append(loginTab, registerTab);

  const loginForm = buildLoginForm(onAuthenticated);
  const registerForm = buildRegisterForm(onAuthenticated);

  card.append(header);
  if (notice) {
    const noticeEl = document.createElement("div");
    noticeEl.className = "auth-notice";
    noticeEl.textContent = notice;
    card.append(noticeEl);
  }
  card.append(tabs, loginForm, registerForm);

  screen.appendChild(card);
  container.appendChild(screen);

  const switchTo = (mode) => {
    const login = mode === "login";
    loginTab.classList.toggle("active", login);
    registerTab.classList.toggle("active", !login);
    loginForm.hidden = !login;
    registerForm.hidden = login;
    const activeForm = login ? loginForm : registerForm;
    const first = activeForm.querySelector("input");
    if (first) first.focus();
  };

  loginTab.addEventListener("click", () => switchTo("login"));
  registerTab.addEventListener("click", () => switchTo("register"));
}

function createTab(label, active) {
  const tab = document.createElement("button");
  tab.type = "button";
  tab.className = `auth-tab${active ? " active" : ""}`;
  tab.textContent = label;
  return tab;
}

function createField(id, labelText, type, placeholder, opts = {}) {
  const wrap = document.createElement("div");
  wrap.className = "field";

  const label = document.createElement("label");
  label.htmlFor = id;
  label.textContent = labelText;

  const input = document.createElement("input");
  input.id = id;
  input.type = type;
  input.placeholder = placeholder;
  if (opts.autocomplete) input.autocomplete = opts.autocomplete;
  if (opts.minLength) input.minLength = opts.minLength;
  if (opts.maxLength) input.maxLength = opts.maxLength;

  wrap.append(label, input);
  return { wrap, input };
}

function createErrorBox() {
  const box = document.createElement("div");
  box.className = "form-error";
  box.hidden = true;
  return box;
}

// Returns an error message string, or null when valid.
function validateRegister(userName, email, password) {
  if (!userName) return "El nombre de usuario es obligatorio.";
  if (userName.length < 3) return "El nombre de usuario debe tener al menos 3 caracteres.";
  if (userName.length > 50) return "El nombre de usuario no puede superar los 50 caracteres.";
  if (!/^[a-zA-Z0-9._-]+$/.test(userName)) {
    return "El nombre de usuario solo admite letras, números, '.', '-' y '_'.";
  }

  if (!email) return "El correo es obligatorio.";
  if (email.length > 254) return "El correo no puede superar los 254 caracteres.";
  if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) return "El correo no es válido.";

  if (!password) return "La contraseña es obligatoria.";
  if (password.length < 8) return "La contraseña debe tener al menos 8 caracteres.";
  if (password.length > 72) return "La contraseña no puede superar los 72 caracteres.";

  return null;
}

function buildLoginForm(onAuthenticated) {
  const form = document.createElement("form");
  form.className = "auth-form";
  form.noValidate = true;

  const email = createField("auth-email", "Correo", "email", "usuario@kaboom.local", {
    autocomplete: "email",
    maxLength: 254,
  });
  const password = createField("auth-password", "Contraseña", "password", "••••••••", {
    autocomplete: "current-password",
  });

  const error = createErrorBox();

  const cta = document.createElement("button");
  cta.type = "submit";
  cta.className = "btn btn-primary auth-cta";
  cta.textContent = "Entrar";

  form.append(email.wrap, password.wrap, error, cta);

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    const emailValue = email.input.value.trim();
    const passwordValue = password.input.value;
    if (!emailValue) {
      error.textContent = "El correo es obligatorio.";
      error.hidden = false;
      return;
    }
    if (!passwordValue) {
      error.textContent = "La contraseña es obligatoria.";
      error.hidden = false;
      return;
    }

    cta.disabled = true;
    error.hidden = true;
    try {
      const res = await api.login(emailValue, passwordValue);
      setToken(res.token);
      onAuthenticated(res.user);
    } catch (err) {
      error.textContent = err.message || "No se pudo iniciar sesión.";
      error.hidden = false;
      cta.disabled = false;
    }
  });

  return form;
}

function buildRegisterForm(onAuthenticated) {
  const form = document.createElement("form");
  form.className = "auth-form";
  form.noValidate = true;
  form.hidden = true;

  const userName = createField("auth-user", "Usuario", "text", "ana", {
    autocomplete: "username",
    minLength: 3,
    maxLength: 50,
  });
  const email = createField("auth-reg-email", "Correo", "email", "usuario@kaboom.local", {
    autocomplete: "email",
    maxLength: 254,
  });
  const password = createField("auth-reg-password", "Contraseña", "password", "Mínimo 8 caracteres", {
    autocomplete: "new-password",
    minLength: 8,
    maxLength: 72,
  });

  const error = createErrorBox();

  const cta = document.createElement("button");
  cta.type = "submit";
  cta.className = "btn btn-primary auth-cta";
  cta.textContent = "Crear cuenta";

  form.append(userName.wrap, email.wrap, password.wrap, error, cta);

  form.addEventListener("submit", async (e) => {
    e.preventDefault();

    const userNameValue = userName.input.value.trim();
    const emailValue = email.input.value.trim();
    const passwordValue = password.input.value;

    const validationError = validateRegister(userNameValue, emailValue, passwordValue);
    if (validationError) {
      error.textContent = validationError;
      error.hidden = false;
      return;
    }

    cta.disabled = true;
    error.hidden = true;
    try {
      const res = await api.register(userNameValue, emailValue, passwordValue);
      setToken(res.token);
      showToast("Cuenta creada", `Bienvenido, ${res.user.user_name}.`, "success");
      onAuthenticated(res.user);
    } catch (err) {
      error.textContent = err.message || "No se pudo crear la cuenta.";
      error.hidden = false;
      cta.disabled = false;
    }
  });

  return form;
}
