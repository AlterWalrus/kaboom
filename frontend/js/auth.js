import { api, setToken } from "./api.js";

// Full Login / Register view. Replaces the temporary auth stub and follows the
// Cassette Futurism guide in docs/frontend-design.md §4.1.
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
  brand.textContent = "💣 KABOOM";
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
  input.required = true;
  input.placeholder = placeholder;
  if (opts.autocomplete) input.autocomplete = opts.autocomplete;
  if (opts.minLength) input.minLength = opts.minLength;
  if (opts.maxLength) input.maxLength = opts.maxLength;

  wrap.append(label, input);
  return { wrap, input };
}

function createErrorBox() {
  const box = document.createElement("div");
  box.className = "auth-error";
  box.hidden = true;
  return box;
}

function buildLoginForm(onAuthenticated) {
  const form = document.createElement("form");
  form.className = "auth-form";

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
    cta.disabled = true;
    error.hidden = true;
    try {
      const res = await api.login(email.input.value.trim(), password.input.value);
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
    cta.disabled = true;
    error.hidden = true;
    try {
      const res = await api.register(
        userName.input.value.trim(),
        email.input.value.trim(),
        password.input.value
      );
      setToken(res.token);
      onAuthenticated(res.user);
    } catch (err) {
      error.textContent = err.message || "No se pudo crear la cuenta.";
      error.hidden = false;
      cta.disabled = false;
    }
  });

  return form;
}
