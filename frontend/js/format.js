// Shared display formatters.

// Formats a duration in hours for the UI. null/undefined (no data) renders "--".
export function formatHours(hours) {
  if (hours === null || hours === undefined) return "--";
  if (hours < 1) return `${Math.round(hours * 60)} min`;
  if (hours < 24) return `${hours.toFixed(1)} h`;
  const days = (hours / 24).toFixed(1);
  return `${days} d (${hours.toFixed(1)} h)`;
}
