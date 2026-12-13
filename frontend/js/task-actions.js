import { api } from "./api.js";
import { showToast } from "./toast.js";

export function createTaskActions({ getBoard, getBoardView, refresh, onApiError }) {
  async function saveWip(stageId, wipLimit) {
    try {
      await api.updateStage(stageId, { wip_limit: wipLimit });
      await refresh();
      showToast("Límite WIP actualizado", wipLimit === 0 ? "Columna sin límite." : `Nuevo límite: ${wipLimit}.`, "success");
      return true;
    } catch (err) {
      if (err.status === 409) {
        showToast("No se puede bajar el límite (409)", err.message);
        return false;
      }
      onApiError(err, "Error al actualizar límite WIP");
      return false;
    }
  }

  async function saveTask(task, form) {
    const board = getBoard();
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
      if ((board?.labels || []).length > 0) {
        await api.replaceTaskLabels(task.id, form.label_ids);
      }
      await refresh();
      showToast("Tarjeta actualizada", `#${task.id} guardada.`, "success");
      return true;
    } catch (err) {
      if (err.status === 409) {
        const stage = (board?.stages || []).find((s) => s.id === form.targetStageId);
        showToast("Límite WIP alcanzado (409)", `La columna "${stage?.stage_name || "destino"}" está llena.`);
        return false;
      }
      onApiError(err, "Error al guardar tarjeta");
      return false;
    }
  }

  async function deleteTask(taskId) {
    try {
      await api.deleteTask(taskId);
      await refresh();
      showToast("Tarjeta eliminada", `#${taskId} archivada del tablero.`, "success");
      return true;
    } catch (err) {
      onApiError(err, "Error al eliminar tarjeta");
      return false;
    }
  }

  async function createTask(stageId, payload) {
    const board = getBoard();
    try {
      const created = await api.createTask(stageId, payload);
      await refresh();
      showToast("Tarjeta creada", `#${created.id} añadida al tablero.`, "success");
      return true;
    } catch (err) {
      if (err.status === 409) {
        const stage = (board?.stages || []).find((s) => s.id === stageId);
        const stageName = stage ? stage.stage_name : "destino";
        showToast("Límite WIP alcanzado (409)", `No se pueden crear más tarjetas en "${stageName}".`);
        return false;
      }
      onApiError(err, "Error al crear tarjeta");
      return false;
    }
  }

  async function moveTask(taskId, targetStageId) {
    const board = getBoard();
    const boardView = getBoardView();
    try {
      await api.moveTask(taskId, targetStageId);
      await refresh();
    } catch (err) {
      if (err.status === 409) {
        const stage = (board?.stages || []).find((s) => s.id === targetStageId);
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
      onApiError(err, "Error al mover tarjeta");
    }
  }

  return { saveWip, saveTask, deleteTask, createTask, moveTask };
}
