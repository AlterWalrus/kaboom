export const API_BASE = window.KABOOM_API_BASE || "http://localhost:8080";
const TOKEN_KEY = "kaboom_token";

export class ApiError extends Error {
  constructor(status, code, message, details = null) {
    super(message || code || `HTTP ${status}`);
    this.status = status;
    this.code = code;
    this.details = details;
  }
}

export function getToken() {
  return localStorage.getItem(TOKEN_KEY) || "";
}

export function setToken(token) {
  if (token) {
    localStorage.setItem(TOKEN_KEY, token);
  } else {
    localStorage.removeItem(TOKEN_KEY);
  }
}

export async function request(path, options = {}) {
  const headers = { ...(options.headers || {}) };
  if (options.body !== undefined) {
    headers["Content-Type"] = "application/json";
  }

  const token = getToken();
  if (token && !options.skipAuth) {
    headers["Authorization"] = `Bearer ${token}`;
  }

  const res = await fetch(`${API_BASE}${path}`, {
    method: options.method || "GET",
    headers,
    body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
  });

  if (res.status === 204) return null;

  let data = null;
  try {
    data = await res.json();
  } catch {
    data = null;
  }

  if (!res.ok) {
    if (res.status === 401) setToken("");
    const errCode = data?.error?.code || data?.error || data?.code || "request_failed";
    const errMsg = data?.error?.message || data?.message || `Error ${res.status}`;
    throw new ApiError(res.status, errCode, errMsg, data);
  }

  return data;
}

export const api = {
  health: () => request("/health/db", { skipAuth: true }),
  login: (email, password) =>
    request("/auth/login", { method: "POST", body: { email, password }, skipAuth: true }),
  register: (userName, email, password) =>
    request("/auth/register", {
      method: "POST",
      body: { user_name: userName, email, password },
      skipAuth: true,
    }),
  me: () => request("/auth/me"),
  listBoards: () => request("/boards"),
  createBoard: (boardName, description) =>
    request("/boards", { method: "POST", body: { board_name: boardName, description } }),
  getBoard: (id) => request(`/boards/${id}`),
  updateBoard: (id, payload) => request(`/boards/${id}`, { method: "PUT", body: payload }),
  deleteBoard: (id) => request(`/boards/${id}`, { method: "DELETE" }),
  createStage: (boardId, payload) =>
    request(`/boards/${boardId}/stages`, { method: "POST", body: payload }),
  reorderStages: (boardId, ids) =>
    request(`/boards/${boardId}/stages/order`, { method: "PUT", body: { stage_ids: ids } }),
  deleteStage: (stageId) => request(`/stages/${stageId}`, { method: "DELETE" }),
  createLabel: (boardId, payload) =>
    request(`/boards/${boardId}/labels`, { method: "POST", body: payload }),
  updateLabel: (labelId, payload) =>
    request(`/labels/${labelId}`, { method: "PUT", body: payload }),
  deleteLabel: (labelId) => request(`/labels/${labelId}`, { method: "DELETE" }),
  getBoardMetrics: (id) => request(`/boards/${id}/metrics`),
  listBoardMovements: (id) => request(`/boards/${id}/movements`),
  listBoardActivity: (id) => request(`/boards/${id}/activity`),
  updateStage: (stageId, payload) =>
    request(`/stages/${stageId}`, { method: "PUT", body: payload }),
  moveTask: (taskId, stageId, position) =>
    request(`/tasks/${taskId}/move`, {
      method: "POST",
      body: position !== undefined ? { stage_id: stageId, position } : { stage_id: stageId },
    }),
  createTask: (stageId, payload) =>
    request(`/stages/${stageId}/tasks`, { method: "POST", body: payload }),
  updateTask: (taskId, payload) =>
    request(`/tasks/${taskId}`, { method: "PUT", body: payload }),
  replaceTaskLabels: (taskId, labelIds) =>
    request(`/tasks/${taskId}/labels`, { method: "PUT", body: { label_ids: labelIds } }),
  listTaskMovements: (taskId) => request(`/tasks/${taskId}/movements`),
  deleteTask: (taskId) => request(`/tasks/${taskId}`, { method: "DELETE" }),
  listPriorities: () => request("/priorities"),
  listUsers: () => request("/users"),
};
