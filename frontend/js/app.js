import { api, getToken, setToken } from "./api.js";
import { renderAuth } from "./auth.js";
import { renderBoardView } from "./board.js";
import { createBoardAdmin } from "./board-admin.js";
import { createBoardModal } from "./board-modal.js";
import { createConfirmModal } from "./confirm-modal.js";
import { createFiltersBar } from "./filters.js";
import { formatHours } from "./format.js";
import { createAvatar } from "./gravatar.js";
import { createTaskDrawer } from "./task-drawer.js";
import { createTaskActions } from "./task-actions.js";
import { createTaskModal } from "./task-modal.js";
import { initTheme } from "./theme.js";
import { showToast } from "./toast.js";
import { createWipModal } from "./wip-modal.js";
import { buildStageEntryMap, computeBoardKpis } from "./wip.js";
import { createBoardSocket } from "./ws.js";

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
const kpiCycle = document.getElementById("kpi-cycle");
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

const taskActions = createTaskActions({
  getBoard: () => state.currentBoard,
  getBoardView: () => boardView,
  refresh: () => refreshCurrentBoard(),
  onApiError: handleApiError,
});
const taskModal = createTaskModal(taskActions.createTask);
const boardModal = createBoardModal(handleSaveBoard);
const confirmModal = createConfirmModal();
const boardAdmin = createBoardAdmin({
  getBoard: () => state.currentBoard,
  refresh: () => refreshCurrentBoard(),
  confirmModal,
  onApiError: handleApiError,
});
const wipModal = createWipModal(taskActions.saveWip);
const taskDrawer = createTaskDrawer({
  onSave: taskActions.saveTask,
  onDelete: taskActions.deleteTask,
});
const filtersBar = createFiltersBar({
  onChange: drawCurrentBoard,
});

let wsRefreshTimer = null;
const boardSocket = createBoardSocket({
  onEvent: (msg) => {
    if (!state.currentBoard) return;
    if (msg.board_id !== 0 && msg.board_id !== state.currentBoard.id) return;
    if (msg.type === "board_deleted") {
      loadWorkspace();
      return;
    }
    if (boardView.querySelector(".dragging")) return;
    clearTimeout(wsRefreshTimer);
    wsRefreshTimer = setTimeout(() => {
      refreshCurrentBoard().catch(() => {});
    }, 150);
  },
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
    onMoveTask: taskActions.moveTask,
    onOpenCreate: (stageId) => openCreateModal(stageId),
    onSelectTask: openTaskDrawer,
    onEditWip: (stage) => wipModal.open(stage),
    onCreateStage: boardAdmin.openStageModal,
    onDeleteStage: boardAdmin.deleteStage,
    onMoveStage: boardAdmin.moveStage,
    getUserEmail: (userId) => state.users.find((u) => u.id === userId)?.email,
  });
}

async function refreshCurrentBoard(boardId = state.currentBoard?.id) {
  if (!boardId) return;
  const [board, movements, metrics] = await Promise.all([
    api.getBoard(boardId),
    api.listBoardMovements(boardId),
    api.getBoardMetrics(boardId),
  ]);
  state.currentBoard = board;
  kpiCycle.textContent = formatHours(metrics.cycle_time?.average_hours);
  state.stageEntryMap = buildStageEntryMap(movements, board.tasks);
  filtersBar.setOptions({
    priorities: state.priorities,
    users: state.users,
    labels: board.labels || [],
  });
  filtersBar.setVisible(true);
  drawCurrentBoard();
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

function openCreateModal(defaultStageId) {
  if (!state.currentBoard) return;
  taskModal.open({
    stages: state.currentBoard.stages || [],
    priorities: state.priorities,
    labels: state.currentBoard.labels || [],
    defaultStageId,
  });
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
    boardSocket.connect(boardId);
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
      boardSocket.disconnect();
      setBoardControls(false);
      state.currentBoard = null;
      kpiWip.textContent = "--";
      kpiDone.textContent = "--";
      kpiCycle.textContent = "--";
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
  boardSocket.disconnect();
  setBoardControls(false);
  userBadge.hidden = true;
  logoutBtn.hidden = true;
  filtersBar.setVisible(false);
  kpiWip.textContent = "--";
  kpiDone.textContent = "--";
  kpiCycle.textContent = "--";
  topbar.hidden = true;
  renderAuth(boardView, enterWorkspace, notice);
}

function enterWorkspace(user) {
  state.user = user;
  if (user) {
    userBadge.replaceChildren(createAvatar(user.email, 20, user.user_name), user.user_name);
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
labelsBtn.addEventListener("click", boardAdmin.openLabels);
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
    boardAdmin.closeModals();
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