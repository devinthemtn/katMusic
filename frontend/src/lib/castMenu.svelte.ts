// The "Play on" menu: pick a speaker (Google Home / Nest, a speaker group,
// a Chromecast) or this computer.
import { PlayerService } from "../../bindings/katmusic/services";
import type { Device } from "../../bindings/katmusic/internal/cast/models";
import { menu, type MenuItem } from "./contextMenu.svelte";
import { openAt } from "./bookMenus";
import { call, player, showError } from "./player.svelte";

const title = "Play on";

// the speakers found last time, shown at once while a new search runs
let known: Device[] = [];
let searching = false;

function items(): MenuItem[] {
  const current = player.cast.device?.id;
  const list: MenuItem[] = [
    {
      label: "This computer",
      icon: current ? "computer" : "check",
      action: () => call(PlayerService.StopCasting()),
    },
  ];
  if (known.length || searching) list.push("separator");
  for (const d of known) {
    list.push({
      label: d.name,
      icon: d.id === current ? "check" : d.model === "Google Cast Group" ? "speakers" : "speaker",
      action: () => {
        if (d.id !== current) call(PlayerService.CastTo(d.id));
      },
    });
  }
  if (searching) list.push({ label: "Searching for speakers…", icon: "search", action: () => {}, disabled: true });
  else if (!known.length) list.push("separator", { label: "No speakers found", action: () => {}, disabled: true });
  return list;
}

export function castMenu(e: MouseEvent) {
  openAt(e, items(), title);
  if (searching) return;
  searching = true;
  PlayerService.ListCastDevices()
    .then((devs) => {
      known = devs ?? [];
    })
    .catch(showError)
    .finally(() => {
      searching = false;
      if (menu.open && menu.title === title) menu.items = items();
    });
}

/** The bar's label while casting: "Kitchen speaker", or "Connecting…". */
export function castLabel(): string {
  if (player.cast.connecting) return `Connecting to ${player.cast.connecting}…`;
  return player.cast.device?.name ?? "";
}
