import { api } from "./api.js";
import { createLabelsModal } from "./labels-modal.js";
import { createStageModal } from "./stage-modal.js";
import { showToast } from "./toast.js";

// Stage and label management for the current board. Owns the stage and labels
// modals; every mutation refreshes the board and shows a Spanish toast.
//   getBoard()          -> the board currently displayed (or null)
//   refresh()           -> reloads and redraws that board
//   confirmModal        -> styled confirm (see confirm-modal.js)
//   onApiError(err, t)  -> shared handler for unexpected errors (401, 500...)
export function createBoardAdmin({ getBoard, refresh, confirmModal, onApiError }) {
  const stageModal = createStageModal(handleCreateStage);
  const labelsModal = createLabelsModal({
    onCreate: handleCreateLabel,
    onUpdate: handleUpdateLabel,
    onDelete: handleDeleteLabel,
  });

  async function handleCreateStage(name, wipLimit) {
    try {
      await api.createStage(getBoard().id, { stage_name: name, wip_limit: wipLimit });
      await refresh();
      showToast("Columna creada", `"${name}" se añadió al final del tablero.`, "success");
      return true;
    } catch (err) {
      onApiError(err, "Error al crear columna");
      return false;
    }
  }

  async function deleteStage(stage) {
    const confirmed = await confirmModal.ask({
      title: "Eliminar columna",
      text: `¿Eliminar la columna "${stage.stage_name}"? Solo es posible si no tiene tarjetas ni historial.`,
    });
    if (!confirmed) return;
    try {
      await api.deleteStage(stage.id);
      await refresh();
      showToast("Columna eliminada", `"${stage.stage_name}" ya no está en el tablero.`, "success");
    } catch (err) {
      if (err.code === "stage_in_use") {
        showToast("No se puede eliminar (409)", "La etapa tiene tareas o historial asociado.");
        return;
      }
      onApiError(err, "Error al eliminar columna");
    }
  }

  // direction: -1 moves the stage one slot left, +1 one slot right.
  async function moveStage(stageId, direction) {
    const board = getBoard();
    const ids = [...(board?.stages || [])].sort((a, b) => a.position - b.position).map((s) => s.id);
    const from = ids.indexOf(stageId);
    const to = from + direction;
    if (from < 0 || to < 0 || to >= ids.length) return;
    [ids[from], ids[to]] = [ids[to], ids[from]];
    try {
      await api.reorderStages(board.id, ids);
      await refresh();
      showToast("Columna movida", "El orden de las columnas se actualizó.", "success");
    } catch (err) {
      onApiError(err, "Error al reordenar columnas");
    }
  }

  // Runs a label mutation, refreshes the board and the open manager, and maps
  // 409 label_name_taken to a Spanish toast. Returns true on success.
  async function runLabelAction(action, successTitle, successText, errorTitle) {
    try {
      await action();
      await refresh();
      labelsModal.render(getBoard().labels || []);
      showToast(successTitle, successText, "success");
      return true;
    } catch (err) {
      if (err.code === "label_name_taken") {
        const msg = "Ya existe una etiqueta con ese nombre en el tablero.";
        labelsModal.showError(msg);
        showToast("Etiqueta duplicada (409)", msg);
        return false;
      }
      onApiError(err, errorTitle);
      return false;
    }
  }

  function handleCreateLabel(name, color) {
    return runLabelAction(
      () => api.createLabel(getBoard().id, { name, color }),
      "Etiqueta creada",
      `"${name}" ya está disponible.`,
      "Error al crear etiqueta"
    );
  }

  function handleUpdateLabel(label, payload) {
    return runLabelAction(
      () => api.updateLabel(label.id, payload),
      "Etiqueta actualizada",
      `"${payload.name}" se guardó.`,
      "Error al actualizar etiqueta"
    );
  }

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

  return {
    openStageModal: () => stageModal.open(),
    openLabels: () => labelsModal.open(getBoard()?.labels || []),
    closeModals: () => {
      stageModal.close();
      labelsModal.close();
    },
    deleteStage,
    moveStage,
  };
}
