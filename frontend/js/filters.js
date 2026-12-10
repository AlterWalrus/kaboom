// frontend/js/filters.js

function getTaskPriorityId(task) {
  return task.priority_id ?? task.priority?.id ?? null;
}

function getTaskAssigneeId(task) {
  return task.assignee_id ?? task.assignee?.id ?? null;
}

function taskHasLabel(task, labelId) {
  if (Array.isArray(task.label_ids)) {
    return task.label_ids.some((id) => Number(id) === labelId);
  }
  if (Array.isArray(task.labels)) {
    return task.labels.some((lbl) => Number(typeof lbl === "object" ? lbl.id : lbl) === labelId);
  }
  return false;
}

export function createFiltersBar({ onChange }) {
  const filters = {
    priorityId: "",
    assigneeId: "",
    labelId: "",
  };

  // Create bar element and mount it right above #board-view
  const bar = document.createElement("section");
  bar.id = "filters-bar";
  bar.className = "filters-bar";
  bar.hidden = true;
  bar.setAttribute("aria-label", "Filtros del tablero");

  bar.innerHTML = `
    <div class="filter-group">
      <label class="filter-label" for="filter-priority">Prioridad</label>
      <select id="filter-priority" class="filter-select">
        <option value="">Todas</option>
      </select>
    </div>

    <div class="filter-group">
      <label class="filter-label" for="filter-assignee">Asignado</label>
      <select id="filter-assignee" class="filter-select">
        <option value="">Todos</option>
        <option value="unassigned">Sin asignar</option>
      </select>
    </div>

    <div class="filter-group">
      <label class="filter-label" for="filter-label">Etiqueta</label>
      <select id="filter-label" class="filter-select">
        <option value="">Todas</option>
      </select>
    </div>

    <div class="filters-meta">
      <span class="filters-count" id="filters-count"></span>
      <button type="button" class="filters-clear-btn" id="filters-clear-btn" hidden>
        Limpiar filtros
      </button>
    </div>
  `;

  const boardView = document.getElementById("board-view");
  if (boardView && boardView.parentNode) {
    boardView.parentNode.insertBefore(bar, boardView);
  }

  const prioritySelect = bar.querySelector("#filter-priority");
  const assigneeSelect = bar.querySelector("#filter-assignee");
  const labelSelect = bar.querySelector("#filter-label");
  const countEl = bar.querySelector("#filters-count");
  const clearBtn = bar.querySelector("#filters-clear-btn");

  function syncActiveStyles() {
    prioritySelect.classList.toggle("is-active", Boolean(filters.priorityId));
    assigneeSelect.classList.toggle("is-active", Boolean(filters.assigneeId));
    labelSelect.classList.toggle("is-active", Boolean(filters.labelId));
    clearBtn.hidden = !hasActiveFilters();
  }

  function hasActiveFilters() {
    return Boolean(filters.priorityId || filters.assigneeId || filters.labelId);
  }

  prioritySelect.addEventListener("change", (e) => {
    filters.priorityId = e.target.value;
    syncActiveStyles();
    onChange?.();
  });

  assigneeSelect.addEventListener("change", (e) => {
    filters.assigneeId = e.target.value;
    syncActiveStyles();
    onChange?.();
  });

  labelSelect.addEventListener("change", (e) => {
    filters.labelId = e.target.value;
    syncActiveStyles();
    onChange?.();
  });

  clearBtn.addEventListener("click", () => {
    reset();
    onChange?.();
  });

  function populateSelect(selectEl, items, defaultOptions, getLabel) {
    const previous = selectEl.value;
    selectEl.replaceChildren();

    defaultOptions.forEach(({ value, text }) => {
      const opt = document.createElement("option");
      opt.value = value;
      opt.textContent = text;
      selectEl.appendChild(opt);
    });

    (items || []).forEach((item) => {
      const opt = document.createElement("option");
      opt.value = String(item.id);
      opt.textContent = getLabel(item);
      selectEl.appendChild(opt);
    });

    // Preserve previous selection if it still exists
    const exists = Array.from(selectEl.options).some((o) => o.value === previous);
    selectEl.value = exists ? previous : "";
  }

  function setOptions({ priorities = [], users = [], labels = [] }) {
    populateSelect(
      prioritySelect,
      priorities,
      [{ value: "", text: "Todas" }],
      (p) => p.priority_name || p.name || `Prioridad #${p.id}`
    );

    populateSelect(
      assigneeSelect,
      users,
      [
        { value: "", text: "Todos" },
        { value: "unassigned", text: "Sin asignar" },
      ],
      (u) => u.user_name || u.name || `Usuario #${u.id}`
    );

    populateSelect(
      labelSelect,
      labels,
      [{ value: "", text: "Todas" }],
      (l) => l.label_name || l.name || `Etiqueta #${l.id}`
    );

    filters.priorityId = prioritySelect.value;
    filters.assigneeId = assigneeSelect.value;
    filters.labelId = labelSelect.value;
    syncActiveStyles();
  }

  function filterBoard(board) {
    if (!board) return board;
    const allTasks = Array.isArray(board.tasks) ? board.tasks : [];

    if (!hasActiveFilters()) {
      countEl.textContent = "";
      return board;
    }

    const filteredTasks = allTasks.filter((task) => {
      if (filters.priorityId) {
        if (String(getTaskPriorityId(task)) !== filters.priorityId) return false;
      }

      if (filters.assigneeId) {
        const assigneeId = getTaskAssigneeId(task);
        if (filters.assigneeId === "unassigned") {
          if (assigneeId !== null && assigneeId !== undefined) return false;
        } else if (String(assigneeId) !== filters.assigneeId) {
          return false;
        }
      }

      if (filters.labelId) {
        if (!taskHasLabel(task, Number(filters.labelId))) return false;
      }

      return true;
    });

    countEl.textContent = `Mostrando ${filteredTasks.length} de ${allTasks.length} tarjetas`;
    return {
      ...board,
      tasks: filteredTasks,
    };
  }

  function reset() {
    filters.priorityId = "";
    filters.assigneeId = "";
    filters.labelId = "";
    prioritySelect.value = "";
    assigneeSelect.value = "";
    labelSelect.value = "";
    countEl.textContent = "";
    syncActiveStyles();
  }

  function setVisible(visible) {
    bar.hidden = !visible;
  }

  return {
    setOptions,
    filterBoard,
    reset,
    setVisible,
    hasActiveFilters,
  };
}