"use strict";

// Test client for the KABOOM API. Plain JS, no build step, no framework.
// It drives every endpoint in docs/api.md so the API can be exercised by hand.

const LS_TOKEN = "kaboom.token";
const LS_API = "kaboom.api";
const DEFAULT_API = "http://localhost:8080";

const state = {
  token: localStorage.getItem(LS_TOKEN) || null,
  apiBase: localStorage.getItem(LS_API) || DEFAULT_API,
  me: null,
  boards: [],
  board: null,       // current board detail
  users: [],
  priorities: [],
  taskStageId: null, // stage id when creating a task
  taskId: null,      // task id when editing (null = create)
  editingStage: null, // stage id when editing a stage
};

const $ = (sel) => document.querySelector(sel);

// ---------------------------------------------------------------------------
// API helper
// ---------------------------------------------------------------------------
async function api(method, path, body) {
  const headers = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (state.token) headers["Authorization"] = "Bearer " + state.token;

  const res = await fetch(state.apiBase + path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  });

  if (res.status === 204) return null;

  let data = null;
  try { data = await res.json(); } catch (_) { /* empty body */ }

  if (!res.ok) {
    const err = (data && data.error) || {};
    const e = new Error(err.message || (res.status + " " + res.statusText));
    e.code = err.code;
    e.details = err.details;
    throw e;
  }
  return data;
}

function flash(message, isError) {
  const el = $("#flash");
  if (!message) { el.hidden = true; return; }
  el.textContent = message;
  el.style.background = isError ? "#fff3f3" : "#f1fbf1";
  el.style.borderBottomColor = isError ? "#ffc9c9" : "#c9f0c9";
  el.style.color = isError ? "var(--danger)" : "#2b8a3e";
  el.hidden = false;
}

function fail(err) {
  if (err.code === "invalid_token" || err.code === "missing_token") {
    logout();
    flash("Sesión cerrada: " + err.message, true);
    return;
  }
  const msg = err.code ? err.code + ": " + err.message : err.message;
  flash(msg, true);
}

// ---------------------------------------------------------------------------
// Auth
// ---------------------------------------------------------------------------
function renderAuth() {
  const el = $("#auth");
  el.innerHTML = "";

  if (!state.token) {
    const name = document.createElement("input");
    name.id = "auth-name";
    name.placeholder = "usuario";
    name.maxLength = 50;
    const email = document.createElement("input");
    email.id = "auth-email";
    email.placeholder = "email";
    email.maxLength = 254;
    const pass = document.createElement("input");
    pass.id = "auth-pass";
    pass.type = "password";
    pass.placeholder = "contraseña";
    const login = document.createElement("button");
    login.textContent = "Entrar";
    login.onclick = doLogin;
    const register = document.createElement("button");
    register.textContent = "Registrarse";
    register.onclick = doRegister;
    el.append(name, email, pass, login, register);
    return;
  }

  const who = document.createElement("span");
  who.className = "who";
  who.textContent = state.me ? state.me.user_name : "…";
  const logoutBtn = document.createElement("button");
  logoutBtn.textContent = "Salir";
  logoutBtn.onclick = logout;
  el.append(who, logoutBtn);
}

async function doLogin() {
  try {
    const data = await api("POST", "/auth/login", {
      email: $("#auth-email").value,
      password: $("#auth-pass").value,
    });
    setAuth(data);
  } catch (err) { fail(err); }
}

async function doRegister() {
  try {
    const data = await api("POST", "/auth/register", {
      user_name: $("#auth-name").value,
      email: $("#auth-email").value,
      password: $("#auth-pass").value,
    });
    setAuth(data);
  } catch (err) { fail(err); }
}

function setAuth(data) {
  state.token = data.token;
  state.me = data.user;
  localStorage.setItem(LS_TOKEN, state.token);
  renderAuth();
  afterAuth();
}

function logout() {
  state.token = null;
  state.me = null;
  localStorage.removeItem(LS_TOKEN);
  state.board = null;
  renderAuth();
  renderBoards();
  $("#board-view").hidden = true;
  $("#empty").hidden = false;
  $("#empty").textContent = "Inicia sesión para continuar.";
}

// ---------------------------------------------------------------------------
// Init
// ---------------------------------------------------------------------------
async function init() {
  $("#board-form").addEventListener("submit", onCreateBoard);
  $("#board-save").addEventListener("click", onSaveBoard);
  $("#board-delete").addEventListener("click", onDeleteBoard);
  $("#add-stage").addEventListener("click", () => openStageDialog(null));
  $("#label-add").addEventListener("click", onAddLabel);
  $("#stage-form").addEventListener("submit", onSubmitStage);
  $("#task-form").addEventListener("submit", onSubmitTask);
  $("#task-delete").addEventListener("click", onDeleteTask);
  document.querySelectorAll(".tabs button").forEach((b) =>
    b.addEventListener("click", () => switchTab(b.dataset.tab)));
  document.querySelectorAll("[data-close]").forEach((b) =>
    b.addEventListener("click", () => $(b.dataset.close).close()));

  const apiBaseInput = $("#api-base");
  apiBaseInput.value = state.apiBase;
  apiBaseInput.addEventListener("change", () => {
    state.apiBase = apiBaseInput.value.trim() || DEFAULT_API;
    localStorage.setItem(LS_API, state.apiBase);
    checkHealth();
  });

  renderAuth();
  checkHealth();

  if (state.token) {
    try {
      state.me = await api("GET", "/auth/me");
      renderAuth();
      await afterAuth();
    } catch (err) {
      if (err.code === "invalid_token") { logout(); }
      else { fail(err); }
    }
  } else {
    $("#empty").hidden = false;
  }
}

async function afterAuth() {
  $("#empty").hidden = false;
  $("#empty").textContent = "Selecciona un tablero.";
  await Promise.all([loadBoards(), loadUsers(), loadPriorities()]);
}

async function checkHealth() {
  const el = $("#health");
  try {
    const h = await api("GET", "/health");
    const db = await api("GET", "/health/db");
    el.textContent = "● ok";
    el.title = "api " + h.status + " · db " + db.database;
  } catch (_) {
    el.textContent = "● sin conexión";
  }
}

// ---------------------------------------------------------------------------
// Boards
// ---------------------------------------------------------------------------
async function loadBoards() {
  state.boards = await api("GET", "/boards");
  renderBoards();
}

function renderBoards() {
  const list = $("#board-list");
  list.innerHTML = "";
  if (!state.token) return;
  for (const b of state.boards) {
    const li = document.createElement("li");
    li.dataset.id = b.id;
    if (state.board && state.board.id === b.id) li.classList.add("active");

    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = "name";
    btn.textContent = b.board_name;
    btn.onclick = () => selectBoard(b.id);
    li.appendChild(btn);

    const del = document.createElement("button");
    del.type = "button";
    del.className = "danger";
    del.textContent = "×";
    del.title = "Eliminar tablero";
    del.onclick = async (e) => {
      e.stopPropagation();
      if (!confirm("¿Eliminar el tablero «" + b.board_name + "»?")) return;
      try {
        await api("DELETE", "/boards/" + b.id);
        await loadBoards();
        if (state.board && state.board.id === b.id) closeBoard();
      } catch (err) { fail(err); }
    };
    li.appendChild(del);

    list.appendChild(li);
  }
}

async function onCreateBoard(e) {
  e.preventDefault();
  try {
    const created = await api("POST", "/boards", {
      board_name: $("#board-name").value,
      description: $("#board-desc").value,
    });
    $("#board-name").value = "";
    $("#board-desc").value = "";
    await loadBoards();
    await selectBoard(created.id);
  } catch (err) { fail(err); }
}

async function selectBoard(id) {
  state.board = await api("GET", "/boards/" + id);
  renderBoards();
  renderBoard();
}

function closeBoard() {
  state.board = null;
  renderBoards();
  $("#board-view").hidden = true;
  $("#empty").hidden = false;
  $("#empty").textContent = "Selecciona un tablero.";
}

async function onSaveBoard() {
  try {
    await api("PUT", "/boards/" + state.board.id, {
      board_name: $("#board-title-input").value,
      description: $("#board-desc-input").value,
    });
    flash("Guardado", false);
    await selectBoard(state.board.id);
  } catch (err) { fail(err); }
}

async function onDeleteBoard() {
  if (!confirm("¿Eliminar el tablero actual?")) return;
  try {
    await api("DELETE", "/boards/" + state.board.id);
    closeBoard();
    await loadBoards();
  } catch (err) { fail(err); }
}

// ---------------------------------------------------------------------------
// Board rendering
// ---------------------------------------------------------------------------
function renderBoard() {
  const b = state.board;
  $("#board-view").hidden = false;
  $("#empty").hidden = true;

  $("#board-title-input").value = b.board_name;
  $("#board-desc-input").value = b.description;
  renderLabels();
  renderColumns();
}

function renderLabels() {
  const list = $("#labels-list");
  list.innerHTML = "";
  for (const l of state.board.labels) {
    const chip = document.createElement("span");
    chip.className = "label-chip";
    chip.style.background = l.color;
    chip.title = "Renombrar";
    chip.textContent = l.name;

    const x = document.createElement("span");
    x.className = "x";
    x.textContent = "×";
    x.title = "Eliminar etiqueta";
    x.onclick = async (e) => {
      e.stopPropagation();
      if (!confirm("¿Eliminar la etiqueta «" + l.name + "»?")) return;
      try {
        await api("DELETE", "/labels/" + l.id);
        await refreshBoard();
      } catch (err) { fail(err); }
    };
    chip.appendChild(x);

    chip.onclick = async () => {
      const name = prompt("Nombre de la etiqueta", l.name);
      if (!name) return;
      try {
        await api("PUT", "/labels/" + l.id, { name });
        await refreshBoard();
      } catch (err) { fail(err); }
    };
    list.appendChild(chip);
  }
}

async function onAddLabel() {
  const name = prompt("Nombre de la etiqueta");
  if (!name) return;
  const color = prompt("Color (#RRGGBB)", "#888888") || "#888888";
  try {
    await api("POST", "/boards/" + state.board.id + "/labels", { name, color });
    await refreshBoard();
  } catch (err) { fail(err); }
}

function renderColumns() {
  const wrap = $("#columns");
  wrap.innerHTML = "";
  const stages = state.board.stages;

  for (let i = 0; i < stages.length; i++) {
    const s = stages[i];
    const col = document.createElement("div");
    col.className = "column";

    const head = document.createElement("div");
    head.className = "column-head";

    const left = document.createElement("button");
    left.type = "button";
    left.textContent = "←";
    left.disabled = i === 0;
    left.onclick = () => moveStage(i, i - 1);
    const right = document.createElement("button");
    right.type = "button";
    right.textContent = "→";
    right.disabled = i === stages.length - 1;
    right.onclick = () => moveStage(i, i + 1);

    const name = document.createElement("span");
    name.className = "name";
    name.textContent = s.stage_name;
    name.title = "Renombrar";
    name.onclick = () => openStageDialog(s);

    const wip = document.createElement("span");
    wip.className = "wip" + (s.wip_limit > 0 && s.task_count >= s.wip_limit ? " full" : "");
    wip.textContent = s.wip_limit === 0 ? s.task_count + "/∞" : s.task_count + "/" + s.wip_limit;

    const del = document.createElement("button");
    del.type = "button";
    del.className = "danger";
    del.textContent = "×";
    del.title = "Eliminar etapa";
    del.onclick = async () => {
      if (!confirm("¿Eliminar la etapa «" + s.stage_name + "»?")) return;
      try { await api("DELETE", "/stages/" + s.id); await refreshBoard(); }
      catch (err) { fail(err); }
    };

    const add = document.createElement("button");
    add.type = "button";
    add.textContent = "+";
    add.title = "Nueva tarea";
    add.onclick = () => openTaskDialog(null, s.id);

    head.append(left, right, name, wip, del, add);
    col.appendChild(head);

    const tasks = document.createElement("div");
    tasks.className = "tasks";
    const stageTasks = state.board.tasks.filter((t) => t.stage_id === s.id);
    stageTasks.forEach((t, idx) => tasks.appendChild(renderTask(t, s, idx, stageTasks.length)));
    col.appendChild(tasks);

    wrap.appendChild(col);
  }
}

function renderTask(t, stage, index, count) {
  const card = document.createElement("div");
  card.className = "task";

  const row = document.createElement("div");
  row.className = "row1";
  const dot = document.createElement("span");
  dot.className = "dot";
  dot.style.background = t.priority.color;
  const title = document.createElement("span");
  title.className = "title";
  title.textContent = t.title;
  title.onclick = () => openTaskDialog(t.id);
  row.append(dot, title);
  card.appendChild(row);

  const meta = document.createElement("div");
  meta.className = "meta";
  const bits = [];
  if (t.assignee) bits.push("@" + t.assignee.user_name);
  meta.textContent = bits.join(" · ");
  card.appendChild(meta);

  if (t.labels.length) {
    const labels = document.createElement("div");
    labels.className = "task-labels";
    for (const l of t.labels) {
      const c = document.createElement("span");
      c.textContent = l.name;
      c.style.background = l.color;
      labels.appendChild(c);
    }
    card.appendChild(labels);
  }

  const actions = document.createElement("div");
  actions.className = "actions";

  const mk = (txt, fn, title) => {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = txt;
    b.title = title;
    b.onclick = fn;
    return b;
  };

  const stageIds = state.board.stages.map((s) => s.id);
  const si = stageIds.indexOf(stage.id);

  const prev = mk("←", () => moveTask(t, stageIds[si - 1], null), "Mover a la etapa anterior");
  prev.disabled = si === 0;
  const next = mk("→", () => moveTask(t, stageIds[si + 1], null), "Mover a la etapa siguiente");
  next.disabled = si === stageIds.length - 1;
  const up = mk("↑", () => moveTask(t, stage.id, index - 1), "Subir dentro de la etapa");
  up.disabled = index === 0;
  const down = mk("↓", () => moveTask(t, stage.id, index + 1), "Bajar dentro de la etapa");
  down.disabled = index === count - 1;

  actions.append(prev, next, up, down);

  const del = document.createElement("button");
  del.type = "button";
  del.className = "danger";
  del.textContent = "×";
  del.title = "Eliminar tarea";
  del.onclick = async () => {
    if (!confirm("¿Eliminar la tarea «" + t.title + "»?")) return;
    try { await api("DELETE", "/tasks/" + t.id); await refreshBoard(); }
    catch (err) { fail(err); }
  };
  actions.appendChild(del);

  card.appendChild(actions);
  return card;
}

async function refreshBoard() {
  if (!state.board) return;
  state.board = await api("GET", "/boards/" + state.board.id);
  renderBoard();
}

// ---------------------------------------------------------------------------
// Stages
// ---------------------------------------------------------------------------
function openStageDialog(stage) {
  $("#stage-dialog-title").textContent = stage ? "Editar etapa" : "Nueva etapa";
  $("#stage-name").value = stage ? stage.stage_name : "";
  $("#stage-wip").value = stage ? stage.wip_limit : 0;
  state.editingStage = stage ? stage.id : null;
  $("#stage-dialog").showModal();
}

async function onSubmitStage(e) {
  e.preventDefault();
  const name = $("#stage-name").value;
  const wip = parseInt($("#stage-wip").value, 10) || 0;
  try {
    if (state.editingStage) {
      await api("PUT", "/stages/" + state.editingStage, { stage_name: name, wip_limit: wip });
    } else {
      await api("POST", "/boards/" + state.board.id + "/stages", { stage_name: name, wip_limit: wip });
    }
    $("#stage-dialog").close();
    await refreshBoard();
  } catch (err) { fail(err); }
}

async function moveStage(from, to) {
  const ids = state.board.stages.map((s) => s.id);
  const [x] = ids.splice(from, 1);
  ids.splice(to, 0, x);
  try {
    await api("PUT", "/boards/" + state.board.id + "/stages/order", { stage_ids: ids });
    await refreshBoard();
  } catch (err) { fail(err); }
}

// ---------------------------------------------------------------------------
// Tasks
// ---------------------------------------------------------------------------
async function openTaskDialog(taskId, stageId) {
  state.taskId = taskId;
  state.taskStageId = stageId;
  $("#task-dialog-title").textContent = taskId ? "Editar tarea" : "Nueva tarea";
  $("#task-delete").hidden = !taskId;
  $("#task-movements").hidden = !taskId;

  renderPriorityOptions();
  renderAssigneeOptions();

  let task = null;
  if (taskId) {
    task = await api("GET", "/tasks/" + taskId);
    $("#task-title").value = task.title;
    $("#task-description").value = task.description;
    $("#task-priority").value = String(task.priority.id);
    $("#task-assignee").value = task.assignee ? String(task.assignee.id) : "";
    renderTaskLabelChecks(task.labels.map((l) => l.id));
    loadTaskMovements(taskId);
  } else {
    $("#task-title").value = "";
    $("#task-description").value = "";
    $("#task-priority").value = "2";
    $("#task-assignee").value = "";
    renderTaskLabelChecks([]);
  }

  $("#task-dialog").showModal();
}

function renderPriorityOptions() {
  const sel = $("#task-priority");
  sel.innerHTML = "";
  for (const p of state.priorities) {
    const o = document.createElement("option");
    o.value = String(p.id);
    o.textContent = p.priority_name;
    sel.appendChild(o);
  }
}

function renderAssigneeOptions() {
  const sel = $("#task-assignee");
  sel.innerHTML = "";
  const none = document.createElement("option");
  none.value = "";
  none.textContent = "Sin asignar";
  sel.appendChild(none);
  for (const u of state.users) {
    const o = document.createElement("option");
    o.value = String(u.id);
    o.textContent = u.user_name;
    sel.appendChild(o);
  }
}

function renderTaskLabelChecks(selectedIds) {
  const wrap = $("#task-labels");
  wrap.innerHTML = "";
  for (const l of state.board.labels) {
    const label = document.createElement("label");
    const cb = document.createElement("input");
    cb.type = "checkbox";
    cb.value = String(l.id);
    cb.checked = selectedIds.includes(l.id);
    const txt = document.createElement("span");
    txt.textContent = l.name;
    label.append(cb, txt);
    wrap.appendChild(label);
  }
}

async function loadTaskMovements(taskId) {
  const list = $("#task-movements-list");
  list.innerHTML = "";
  try {
    const moves = await api("GET", "/tasks/" + taskId + "/movements");
    for (const m of moves) {
      const li = document.createElement("li");
      const from = m.from_stage ? m.from_stage.stage_name : "—";
      const who = m.user ? " · " + m.user.user_name : "";
      li.textContent = from + " → " + m.to_stage.stage_name + who;
      list.appendChild(li);
    }
  } catch (err) { fail(err); }
}

function selectedLabelIds() {
  return Array.from(document.querySelectorAll("#task-labels input:checked"))
    .map((c) => parseInt(c.value, 10));
}

async function onSubmitTask(e) {
  e.preventDefault();
  const title = $("#task-title").value;
  const description = $("#task-description").value;
  const priorityId = parseInt($("#task-priority").value, 10);
  const assigneeVal = $("#task-assignee").value;
  const assigneeId = assigneeVal === "" ? null : parseInt(assigneeVal, 10);
  const labelIds = selectedLabelIds();

  try {
    if (state.taskId) {
      await api("PUT", "/tasks/" + state.taskId, {
        title, description, priority_id: priorityId, assignee_id: assigneeId,
      });
      await api("PUT", "/tasks/" + state.taskId + "/labels", { label_ids: labelIds });
    } else {
      await api("POST", "/stages/" + state.taskStageId + "/tasks", {
        title, description, priority_id: priorityId, assignee_id: assigneeId, label_ids: labelIds,
      });
    }
    $("#task-dialog").close();
    await refreshBoard();
  } catch (err) { fail(err); }
}

async function onDeleteTask() {
  if (!confirm("¿Eliminar la tarea?")) return;
  try {
    await api("DELETE", "/tasks/" + state.taskId);
    $("#task-dialog").close();
    await refreshBoard();
  } catch (err) { fail(err); }
}

async function moveTask(task, stageId, position) {
  try {
    await api("POST", "/tasks/" + task.id + "/move", { stage_id: stageId, position });
    await refreshBoard();
  } catch (err) { fail(err); }
}

// ---------------------------------------------------------------------------
// Users & priorities
// ---------------------------------------------------------------------------
async function loadUsers() { state.users = await api("GET", "/users"); }
async function loadPriorities() { state.priorities = await api("GET", "/priorities"); }

// ---------------------------------------------------------------------------
// Metrics & history tabs
// ---------------------------------------------------------------------------
function switchTab(name) {
  document.querySelectorAll(".tabs button").forEach((b) =>
    b.classList.toggle("active", b.dataset.tab === name));
  $("#tab-board").hidden = name !== "board";
  $("#tab-metrics").hidden = name !== "metrics";
  $("#tab-history").hidden = name !== "history";
  if (name === "metrics") loadMetrics();
  if (name === "history") loadHistory();
}

async function loadMetrics() {
  const wrap = $("#tab-metrics");
  try {
    const m = await api("GET", "/boards/" + state.board.id + "/metrics");
    wrap.innerHTML = "";

    const summary = document.createElement("p");
    summary.className = "muted";
    summary.textContent = m.stage_count + " etapas · " + m.total_tasks + " tareas";
    wrap.appendChild(summary);

    const grid = document.createElement("div");
    grid.className = "metrics-grid";

    grid.appendChild(panel("Etapas", stageTable(m.stages)));
    grid.appendChild(panel(
      "Completado",
      m.completion.average_percentage == null
        ? "—"
        : m.completion.average_percentage + "%",
      completionTable(m.completion.tasks),
    ));
    grid.appendChild(panel(
      "Ciclo",
      m.cycle_time.average_hours == null
        ? "—"
        : m.cycle_time.average_hours + " h · " + m.cycle_time.completed_tasks + " completadas",
      cycleTable(m.cycle_time.tasks),
    ));

    wrap.appendChild(grid);
  } catch (err) { fail(err); }
}

function panel(title, line, extra) {
  const div = document.createElement("div");
  div.className = "panel";
  const h = document.createElement("h3");
  h.textContent = title;
  div.appendChild(h);
  const p = document.createElement("p");
  p.textContent = line;
  div.appendChild(p);
  if (extra) div.appendChild(extra);
  return div;
}

function stageTable(stages) {
  const t = document.createElement("table");
  let html = "<tr><th>Etapa</th><th>WIP</th><th>Estado</th></tr>";
  for (const s of stages) {
    const wip = s.wip_limit === 0 ? s.task_count + "/∞" : s.task_count + "/" + s.wip_limit;
    html += "<tr><td>" + s.stage_name + "</td><td>" + wip + "</td><td>" + s.wip_status + "</td></tr>";
  }
  t.innerHTML = html;
  return t;
}

function completionTable(tasks) {
  if (!tasks.length) return null;
  const t = document.createElement("table");
  let html = "<tr><th>Tarea</th><th>%</th></tr>";
  for (const x of tasks) {
    html += "<tr><td>#" + x.task_id + "</td><td>" + x.percentage + "%</td></tr>";
  }
  t.innerHTML = html;
  return t;
}

function cycleTable(tasks) {
  if (!tasks.length) return null;
  const t = document.createElement("table");
  let html = "<tr><th>Tarea</th><th>Horas</th></tr>";
  for (const x of tasks) {
    html += "<tr><td>#" + x.task_id + "</td><td>" + x.hours + " h</td></tr>";
  }
  t.innerHTML = html;
  return t;
}

async function loadHistory() {
  const wrap = $("#tab-history");
  try {
    const [moves, activity] = await Promise.all([
      api("GET", "/boards/" + state.board.id + "/movements"),
      api("GET", "/boards/" + state.board.id + "/activity"),
    ]);

    wrap.innerHTML = "";
    const grid = document.createElement("div");
    grid.className = "metrics-grid";
    grid.appendChild(panel("Movimientos", moves.length + "", movementList(moves)));
    grid.appendChild(panel("Actividad", activity.length + "", activityList(activity)));
    wrap.appendChild(grid);
  } catch (err) { fail(err); }
}

function movementList(moves) {
  const ul = document.createElement("ul");
  ul.className = "history-list";
  for (const m of moves) {
    const li = document.createElement("li");
    const from = m.from_stage ? m.from_stage.stage_name : "—";
    const who = m.user ? " · " + m.user.user_name : "";
    li.textContent = m.task_title + ": " + from + " → " + m.to_stage.stage_name + who;
    ul.appendChild(li);
  }
  return ul;
}

function activityList(entries) {
  const ul = document.createElement("ul");
  ul.className = "history-list";
  for (const a of entries) {
    const li = document.createElement("li");
    const who = a.user ? a.user.user_name : "";
    let detail = "";
    const p = a.payload;
    if (p && typeof p === "object") {
      detail = Object.entries(p).map(([k, v]) => k + "=" + v).join(" ");
    }
    li.textContent = a.action_type + (who ? " · " + who : "") + (detail ? " · " + detail : "");
    ul.appendChild(li);
  }
  return ul;
}

// ---------------------------------------------------------------------------
init();
