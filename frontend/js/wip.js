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
