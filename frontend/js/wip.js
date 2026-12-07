export function getWipState(count, wipLimit) {
  if (!wipLimit || wipLimit <= 0) {
    return { cls: "unlimited", text: `${count}` };
  }
  if (count >= wipLimit) {
    return { cls: "full", text: `${count}/${wipLimit}` };
  }
  if (count === wipLimit - 1) {
    return { cls: "warn", text: `${count}/${wipLimit}` };
  }
  return { cls: "ok", text: `${count}/${wipLimit}` };
}

export function buildVuMeter(count, wipLimit, cls) {
  if (!wipLimit || wipLimit <= 0) return null;

  const track = document.createElement("div");
  track.className = "vu-meter";
  track.style.gridTemplateColumns = `repeat(${wipLimit}, 1fr)`;

  for (let i = 0; i < wipLimit; i += 1) {
    const seg = document.createElement("span");
    seg.className = i < count ? `vu-seg on ${cls}` : "vu-seg";
    track.appendChild(seg);
  }

  return track;
}

export function computeBoardKpis(board) {
  const stages = [...(board.stages || [])].sort((a, b) => a.position - b.position);
  const maxPos = stages.length > 0 ? stages[stages.length - 1].position : -1;
  const doneIds = new Set(stages.filter((s) => s.position === maxPos && stages.length > 1).map((s) => s.id));

  const tasks = board.tasks || [];
  const doneCount = tasks.filter((t) => doneIds.has(t.stage_id)).length;
  const activeCount = tasks.length - doneCount;
  const totalLimit = stages
    .filter((s) => !doneIds.has(s.id) && s.wip_limit > 0)
    .reduce((acc, s) => acc + s.wip_limit, 0);

  return {
    wipText: totalLimit > 0 ? `${activeCount}/${totalLimit}` : `${activeCount}`,
    doneText: String(doneCount),
  };
}

export function buildStageEntryMap(movements, tasks) {
  const taskStage = new Map((tasks || []).map((t) => [t.id, t.stage_id]));
  const entryMap = new Map();

  (movements || []).forEach((m) => {
    if (!m.task_id || !m.to_stage) return;
    if (taskStage.get(m.task_id) !== m.to_stage.id) return;
    const prev = entryMap.get(m.task_id);
    if (!prev || new Date(m.moved_at) > new Date(prev)) {
      entryMap.set(m.task_id, m.moved_at);
    }
  });

  return entryMap;
}
