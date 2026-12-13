// Shared Material Symbols helper. Renders a Google Material icon as a decorative
// <span> (ligature). aria-hidden keeps the ligature name out of the a11y tree.
export function icon(name) {
  const el = document.createElement("span");
  el.className = "material-symbols-outlined";
  el.setAttribute("aria-hidden", "true");
  el.textContent = name;
  return el;
}
