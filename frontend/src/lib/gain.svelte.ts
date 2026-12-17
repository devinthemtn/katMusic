// Per-song volume adjustments in dB, by path, and the menu that sets them.
import { Events } from "@wailsio/runtime";
import { SvelteMap } from "svelte/reactivity";
import { LibraryService } from "../../bindings/katmusic/services";
import { GainsChanged } from "../../bindings/events";
import { openMenu, type MenuItem } from "./contextMenu.svelte";
import { showError } from "./player.svelte";

export const gains = $state({ map: new SvelteMap<string, number>() });

/** The steps the menu offers, in dB. */
const steps = [6, 3, 0, -3, -6, -9];

let started = false;
export function startGainSync() {
  if (started) return;
  started = true;
  Events.On(GainsChanged, refresh);
  refresh();
}

function refresh() {
  LibraryService.Gains()
    .then((m) => {
      const next = new Map(Object.entries(m ?? {}).filter((e): e is [string, number] => typeof e[1] === "number"));
      for (const p of [...gains.map.keys()]) if (!next.has(p)) gains.map.delete(p);
      for (const [p, g] of next) if (gains.map.get(p) !== g) gains.map.set(p, g);
    })
    .catch(showError);
}

export const gainOf = (path: string) => gains.map.get(path) ?? 0;

export async function setGain(paths: string[], db: number) {
  for (const p of paths) db ? gains.map.set(p, db) : gains.map.delete(p);
  try {
    await LibraryService.SetGain(paths, db);
  } catch (e) {
    showError(e);
    refresh();
  }
}

/** "+3 dB", "−6 dB", or "Normal" for 0. */
export function fmtGain(db: number): string {
  if (!db) return "Normal";
  return `${db > 0 ? "+" : "−"}${Math.abs(db)} dB`;
}

/** Opens the volume adjustment menu at x, y for paths. */
export function gainMenu(x: number, y: number, paths: string[]) {
  const first = gainOf(paths[0]);
  const same = paths.every((p) => gainOf(p) === first);
  const items: MenuItem[] = steps.map((db) => ({
    label: db ? fmtGain(db) + (db > 0 ? " (louder)" : " (quieter)") : "Normal",
    icon: same && first === db ? "check" : undefined,
    action: () => setGain(paths, db),
  }));
  const fake = { clientX: x, clientY: y, preventDefault() {} } as MouseEvent;
  openMenu(fake, items, paths.length > 1 ? `Volume adjustment · ${paths.length} songs` : "Volume adjustment");
}
