// The track details panel: which file it shows ("" when closed).
export const details = $state({ path: "" });

export function openDetails(path: string | undefined) {
  if (path) details.path = path;
}
