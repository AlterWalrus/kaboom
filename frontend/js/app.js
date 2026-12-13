import { api, getToken, setToken } from "./api.js";
import { renderAuth } from "./auth.js";
import { renderBoardView } from "./board.js";
import { createBoardModal } from "./board-modal.js";
import { createConfirmModal } from "./confirm-modal.js";
import { createLabelsModal } from "./labels-modal.js";
import { createFiltersBar } from "./filters.js";
import { createStageModal } from "./stage-modal.js";
import { createTaskDrawer } from "./task-drawer.js";
import { createTaskModal } from "./task-modal.js";
import { initTheme } from "./theme.js";
import { showToast } from "./toast.js";
import { createWipModal } from "./wip-modal.js";
import { buildStageEntryMap, computeBoardKpis } from "./wip.js";

const state = {
  boards: [],
  priorities: [],
  users: [],
  currentBoard: null,
  stageEntryMap: new Map(),
  collapsedIds: new Set(),
  searchQuery: "",
  user: null,
};

const topbar = document.getElementById("topbar");
const boardView = document.getElementById("board-view");
const boardSelect = document.getElementById("board-select");
const openModalBtn = document.getElementById("open-modal-btn");
const searchInput = document.getElementById("search-input");
const kpiWip = document.getElementById("kpi-wip");
const kpiDone = document.getElementById("kpi-done");
const userBadge = document.getElementById("user-badge");
const logoutBtn = document.getElementById("logout-btn");
const editBoardBtn = document.getElementById("edit-board-btn");
const deleteBoardBtn = document.getElementById("delete-board-btn");
const labelsBtn = document.getElementById("labels-btn");
const boardControls = [boardSelect, openModalBtn, editBoardBtn, deleteBoardBtn, labelsBtn];

function setBoardControls(visible) {
  boardControls.forEach((el) => {
    el.hidden = !visible;
  });
}

const taskModal = createTaskModal(handleCreateTask);
const boardModal = createBoardModal(handleSaveBoard);
const confirmModal = createConfirmModal();
const stageModal = createStageModal(handleCreateStage);
const labelsModal = createLabelsModal({
  onCreate: handleCreateLabel,
  onUpdate: handleUpdateLabel,
  onDelete: handleDeleteLabel,
});
const wipModal = createWipModal(handleSaveWip);
const taskDrawer = createTaskDrawer({
  onSave: handleSaveTask,
  onDelete: handleDeleteTask,
});
const filtersBar = createFiltersBar({
  onChange: drawCurrentBoard,
});

async function checkApiStatus() {
  const led = document.getElementById("api-led");
  const label = document.getElementById("api-status");
  try {
    await api.health();
    led.className = "led ok";
    label.textContent = "EN LÍNEA";
  } catch {
    led.className = "led full";
    label.textContent = "SIN CONEXIÓN";
  }
}

function drawCurrentBoard() {
  if (!state.currentBoard) return;
  const kpis = computeBoardKpis(state.currentBoard);
  kpiWip.textContent = kpis.wipText;
  kpiDone.textContent = kpis.doneText;

  const visibleBoard = filtersBar.filterBoard(state.currentBoard);

  renderBoardView(boardView, visibleBoard, state.collapsedIds, state.searchQuery, state.stageEntryMap, {
    onToggleCollapse: (stageId) => {
      if (state.collapsedIds.has(stageId)) {
        state.collapsedIds.delete(stageId);
      } else {
        state.collapsedIds.add(stageId);
      }
      drawCurrentBoard();
    },
    onMoveTask: handleMoveTask,
    onOpenCreate: (stageId) => openCreateModal(stageId),
    onSelectTask: openTaskDrawer,
    onEditWip: (stage) => wipModal.open(stage),
    onCreateStage: () => stageModal.open(),
    onDeleteStage: handleDeleteStage,
    onMoveStage: handleMoveStage,
  });
}

async function refreshCurrentBoard(boardId = state.currentBoard?.id) {
  if (!boardId) return;
  const [board, movements] = await Promise.all([
    api.getBoard(boardId),
    api.listBoardMovements(boardId),
  ]);
  state.currentBoard = board;
  state.stageEntryMap = buildStageEntryMap(movements, board.tasks);
  filtersBar.setOptions({
    priorities: state.priorities,
    users: state.users,
    labels: board.labels || [],
  });
  filtersBar.setVisible(true);
  drawCurrentBoard();
}

async function handleSaveWip(stageId, wipLimit) {
  try {
    await api.updateStage(stageId, { wip_limit: wipLimit });
    await refreshCurrentBoard();
    showToast("Límite WIP actualizado", wipLimit === 0 ? "Columna sin límite." : `Nuevo límite: ${wipLimit}.`, "success");
    return true;
  } catch (err) {
    if (err.status === 409) {
      showToast("No se puede bajar el límite (409)", err.message);
      return false;
    }
    handleApiError(err, "Error al actualizar límite WIP");
    return false;
  }
}

async function handleCreateStage(name, wipLimit) {
  try {
    await api.createStage(state.currentBoard.id, { stage_name: name, wip_limit: wipLimit });
    await refreshCurrentBoard();
    showToast("Columna creada", `"${name}" se añadió al final del tablero.`, "success");
    return true;
  } catch (err) {
    handleApiError(err, "Error al crear columna");
    return false;
  }
}

async function handleDeleteStage(stage) {
  const confirmed = await confirmModal.ask({
    title: "Eliminar columna",
    text: `¿Eliminar la columna "${stage.stage_name}"? Solo es posible si no tiene tarjetas ni historial.`,
  });
  if (!confirmed) return;
  try {
    await api.deleteStage(stage.id);
    await refreshCurrentBoard();
    showToast("Columna eliminada", `"${stage.stage_name}" ya no está en el tablero.`, "success");
  } catch (err) {
    if (err.code === "stage_in_use") {
      showToast("No se puede eliminar (409)", "La etapa tiene tareas o historial asociado.");
      return;
    }
    handleApiError(err, "Error al eliminar columna");
  }
}

// direction: -1 moves the stage one slot left, +1 one slot right.
async function handleMoveStage(stageId, direction) {
  const ids = [...(state.currentBoard?.stages || [])]
    .sort((a, b) => a.position - b.position)
    .map((s) => s.id);
  const from = ids.indexOf(stageId);
  const to = from + direction;
  if (from < 0 || to < 0 || to >= ids.length) return;
  [ids[from], ids[to]] = [ids[to], ids[from]];
  try {
    await api.reorderStages(state.currentBoard.id, ids);
    await refreshCurrentBoard();
    showToast("Columna movida", "El orden de las columnas se actualizó.", "success");
  } catch (err) {
    handleApiError(err, "Error al reordenar columnas");
  }
}

// Runs a label mutation, refreshes the board and the open manager, and maps
// 409 label_name_taken to a Spanish toast. Returns true on success.
async function runLabelAction(action, successTitle, successText, errorTitle) {
  try {
    await action();
    await refreshCurrentBoard();
    labelsModal.render(state.currentBoard.labels || []);
    showToast(successTitle, successText, "success");
    return true;
  } catch (err) {
    if (err.code === "label_name_taken") {
      const msg = "Ya existe una etiqueta con ese nombre en el tablero.";
      labelsModal.showError(msg);
      showToast("Etiqueta duplicada (409)", msg);
      return false;
    }
    handleApiError(err, errorTitle);
    return false;
  }
}

const handleCreateLabel = (name, color) =>
  runLabelAction(
    () => api.createLabel(state.currentBoard.id, { name, color }),
    "Etiqueta creada",
    `"${name}" ya está disponible.`,
    "Error al crear etiqueta"
  );

const handleUpdateLabel = (label, payload) =>
  runLabelAction(
    () => api.updateLabel(label.id, payload),
    "Etiqueta actualizada",
    `"${payload.name}" se guardó.`,
    "Error al actualizar etiqueta"
  );

async function handleDeleteLabel(label) {
  const confirmed = await confirmModal.ask({
    title: "Eliminar etiqueta",
    text: `¿Eliminar la etiqueta "${label.name}"? Se quitará de todas las tarjetas que la usan.`,
  });
  if (!confirmed) return;
  await runLabelAction(
    () => api.deleteLabel(label.id),
    "Etiqueta eliminada",
    `"${label.name}" se quitó del tablero.`,
    "Error al eliminar etiqueta"
  );
}

function openTaskDrawer(task) {
  if (!state.currentBoard) return;
  taskDrawer.open({
    task,
    stages: state.currentBoard.stages || [],
    priorities: state.priorities,
    users: state.users,
    labels: state.currentBoard.labels || [],
    movementsPromise: api.listTaskMovements(task.id),
  });
}

async function handleSaveTask(task, form) {
  try {
    if (form.targetStageId !== task.stage_id) {
      await api.moveTask(task.id, form.targetStageId);
    }
    await api.updateTask(task.id, {
      title: form.title,
      description: form.description,
      priority_id: form.priority_id,
      assignee_id: form.assignee_id,
    });
    if ((state.currentBoard?.labels || []).length > 0) {
      await api.replaceTaskLabels(task.id, form.label_ids);
    }
    await refreshCurrentBoard();
    showToast("Tarjeta actualizada", `#${task.id} guardada.`, "success");
    return true;
  } catch (err) {
    if (err.status === 409) {
      const stage = (state.currentBoard?.stages || []).find((s) => s.id === form.targetStageId);
      showToast("Límite WIP alcanzado (409)", `La columna "${stage?.stage_name || "destino"}" está llena.`);
      return false;
    }
    handleApiError(err, "Error al guardar tarjeta");
    return false;
  }
}

async function handleDeleteTask(taskId) {
  try {
    await api.deleteTask(taskId);
    await refreshCurrentBoard();
    showToast("Tarjeta eliminada", `#${taskId} archivada del tablero.`, "success");
    return true;
  } catch (err) {
    handleApiError(err, "Error al eliminar tarjeta");
    return false;
  }
}

function openCreateModal(defaultStageId) {
  if (!state.currentBoard) return;
  taskModal.open({
    stages: state.currentBoard.stages || [],
    priorities: state.priorities,
    labels: state.currentBoard.labels || [],
    defaultStageId,
  });
}

async function handleCreateTask(stageId, payload) {
  try {
    const created = await api.createTask(stageId, payload);
    await refreshCurrentBoard();
    showToast("Tarjeta creada", `#${created.id} añadida al tablero.`, "success");
    return true;
  } catch (err) {
    if (err.status === 409) {
      const stage = (state.currentBoard?.stages || []).find((s) => s.id === stageId);
      const stageName = stage ? stage.stage_name : "destino";
      showToast("Límite WIP alcanzado (409)", `No se pueden crear más tarjetas en "${stageName}".`);
      return false;
    }
    handleApiError(err, "Error al crear tarjeta");
    return false;
  }
}

async function handleSaveBoard(name, description, editing) {
  try {
    if (editing) {
      await api.updateBoard(editing.id, { board_name: name, description });
      await loadWorkspace(editing.id);
      showToast("Tablero actualizado", `"${name}" se guardó.`, "success");
    } else {
      const created = await api.createBoard(name, description);
      await loadWorkspace();
      showToast("Tablero creado", `"${created.board_name}" está listo.`, "success");
    }
    return true;
  } catch (err) {
    handleApiError(err, editing ? "Error al actualizar tablero" : "Error al crear tablero");
    return false;
  }
}

async function handleDeleteBoard() {
  const board = state.currentBoard;
  if (!board) return;
  const confirmed = await confirmModal.ask({
    title: "Eliminar tablero",
    text: `¿Eliminar "${board.board_name}"? Sus columnas y tarjetas dejarán de estar disponibles.`,
  });
  if (!confirmed) return;
  try {
    await api.deleteBoard(board.id);
    await loadWorkspace();
    showToast("Tablero eliminado", `"${board.board_name}" fue eliminado.`, "success");
  } catch (err) {
    handleApiError(err, "Error al eliminar tablero");
  }
}

async function handleMoveTask(taskId, targetStageId) {
  try {
    await api.moveTask(taskId, targetStageId);
    await refreshCurrentBoard();
  } catch (err) {
    if (err.status === 409) {
      const stage = (state.currentBoard?.stages || []).find((s) => s.id === targetStageId);
      const stageName = stage ? stage.stage_name : "destino";
      const limitInfo = stage && stage.wip_limit > 0 ? ` (${stage.wip_limit}/${stage.wip_limit})` : "";
      showToast(
        "Límite WIP alcanzado (409)",
        `La columna "${stageName}" ya está al máximo${limitInfo}. Completa o mueve una tarjeta antes.`
      );
      const cardEl = boardView.querySelector(`[data-task-id="${taskId}"]`);
      if (cardEl) {
        cardEl.classList.remove("shake");
        void cardEl.offsetWidth;
        cardEl.classList.add("shake");
      }
      return;
    }
    handleApiError(err, "Error al mover tarjeta");
  }
}

function handleApiError(err, fallbackTitle) {
  if (err.status === 401) {
    boot("Tu sesión ha expirado. Vuelve a iniciar sesión.");
    return;
  }
  showToast(fallbackTitle, err.message);
}

async function selectBoard(boardId) {
  try {
    state.collapsedIds.clear();
    filtersBar.reset();
    await refreshCurrentBoard(boardId);
  } catch (err) {
    handleApiError(err, "Error al cargar tablero");
  }
}

async function loadWorkspace(selectId) {
  try {
    const [boards, priorities, users] = await Promise.all([
      api.listBoards(),
      api.listPriorities(),
      api.listUsers(),
    ]);
    state.boards = boards;
    state.priorities = priorities;
    state.users = users;
    boardSelect.replaceChildren();

    if (state.boards.length === 0) {
      setBoardControls(false);
      state.currentBoard = null;
      kpiWip.textContent = "--";
      kpiDone.textContent = "--";
      filtersBar.setVisible(false);
      boardView.replaceChildren();
      const empty = document.createElement("section");
      empty.className = "empty-state";
      const h2 = document.createElement("h2");
      h2.textContent = "Sin tableros";
      const p = document.createElement("p");
      p.textContent = "No hay tableros disponibles todavía. Crea el primero para empezar.";
      const createBtn = document.createElement("button");
      createBtn.type = "button";
      createBtn.className = "btn btn-primary";
      createBtn.textContent = "＋ Crear tablero";
      createBtn.addEventListener("click", () => boardModal.open());
      empty.append(h2, p, createBtn);
      boardView.appendChild(empty);
      return;
    }

    state.boards.forEach((b) => {
      const opt = document.createElement("option");
      opt.value = String(b.id);
      opt.textContent = b.board_name;
      boardSelect.appendChild(opt);
    });

    const newBoardOpt = document.createElement("option");
    newBoardOpt.value = "__new__";
    newBoardOpt.textContent = "＋ Nuevo tablero";
    boardSelect.appendChild(newBoardOpt);

    setBoardControls(true);
    const target = state.boards.find((b) => b.id === selectId) || state.boards[0];
    boardSelect.value = String(target.id);
    await selectBoard(target.id);
  } catch (err) {
    handleApiError(err, "Error de API");
  }
}

function showAuthView(notice) {
  setBoardControls(false);
  userBadge.hidden = true;
  logoutBtn.hidden = true;
  filtersBar.setVisible(false);
  kpiWip.textContent = "--";
  kpiDone.textContent = "--";
  topbar.hidden = true;
  renderAuth(boardView, enterWorkspace, notice);
}

function enterWorkspace(user) {
  state.user = user;
  if (user) {
    userBadge.textContent = user.user_name;
    userBadge.hidden = false;
    logoutBtn.hidden = false;
  }
  topbar.hidden = false;
  loadWorkspace();
}

function logout() {
  setToken("");
  state.user = null;
  state.currentBoard = null;
  state.boards = [];
  boardSelect.replaceChildren();
  showAuthView(null);
}

async function boot(notice) {
  if (!getToken()) {
    showAuthView(notice);
    return;
  }
  try {
    enterWorkspace(await api.me());
  } catch {
    showAuthView("Tu sesión ha expirado. Vuelve a iniciar sesión.");
  }
}

boardSelect.addEventListener("change", (e) => {
  if (e.target.value === "__new__") {
    boardSelect.value = String(state.currentBoard?.id ?? "");
    boardModal.open();
    return;
  }
  selectBoard(Number(e.target.value));
});
logoutBtn.addEventListener("click", logout);
editBoardBtn.addEventListener("click", () => boardModal.open(state.currentBoard));
deleteBoardBtn.addEventListener("click", handleDeleteBoard);
labelsBtn.addEventListener("click", () => labelsModal.open(state.currentBoard?.labels || []));
openModalBtn.addEventListener("click", () => {
  const firstStage = [...(state.currentBoard?.stages || [])].sort((a, b) => a.position - b.position)[0];
  openCreateModal(firstStage?.id);
});

searchInput.addEventListener("input", (e) => {
  state.searchQuery = e.target.value;
  drawCurrentBoard();
});

document.addEventListener("keydown", (e) => {
  const tag = document.activeElement?.tagName;
  const typing = tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT";
  if (e.key === "Escape") {
    if (document.activeElement === searchInput && searchInput.value) {
      searchInput.value = "";
      state.searchQuery = "";
      drawCurrentBoard();
    } else if (document.activeElement === searchInput) {
      searchInput.blur();
    }
    taskModal.close();
    boardModal.close();
    confirmModal.close();
    taskDrawer.close();
    wipModal.close();
    stageModal.close();
    labelsModal.close();
  } else if (!typing && e.key === "/") {
    e.preventDefault();
    searchInput.focus();
  } else if (!typing && e.key.toLowerCase() === "n" && state.currentBoard) {
    e.preventDefault();
    const firstStage = [...(state.currentBoard.stages || [])].sort((a, b) => a.position - b.position)[0];
    openCreateModal(firstStage?.id);
  }
});

initTheme(document.getElementById("theme-toggle"));
checkApiStatus();
boot();

setInterval(() => {
  if (state.currentBoard && !boardView.querySelector(".dragging")) {
    drawCurrentBoard();
  }
}, 60000);