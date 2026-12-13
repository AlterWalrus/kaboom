import { icon } from "./icons.js";

export function showToast(title, message, type = "error") {
  const container = document.getElementById("toast-container");
  if (!container) return;

  const toast = document.createElement("div");
  toast.className = `toast ${type === "success" ? "success" : ""}`;

  const titleEl = document.createElement("div");
  titleEl.className = "toast-title";
  titleEl.append(icon(type === "error" ? "error" : "check_circle"), ` ${title}`);

  const bodyEl = document.createElement("div");
  bodyEl.textContent = message;

  toast.append(titleEl, bodyEl);
  container.appendChild(toast);

  setTimeout(() => toast.remove(), 4000);
}
