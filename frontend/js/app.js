import { api } from "./api.js";
import { initTheme } from "./theme.js";

async function checkApiStatus() {
  const led = document.getElementById("api-led");
  const label = document.getElementById("api-status");
  if (!led || !label) return;

  try {
    await api.health();
    led.className = "led ok";
    label.textContent = "EN LÍNEA";
  } catch {
    led.className = "led full";
    label.textContent = "SIN CONEXIÓN";
  }
}

initTheme(document.getElementById("theme-toggle"));
checkApiStatus();
