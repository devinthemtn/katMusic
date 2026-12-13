// User preferences (theme, mini bar), kept in sync across both windows.
import { Events } from "@wailsio/runtime";
import { UIService } from "../../bindings/katmusic/services";
import type { Settings } from "../../bindings/katmusic/services/models";
import { UiSettings } from "../../bindings/events";

export const settings = $state<Settings>({ theme: "dark", miniOnTop: true, startInMini: false, animateMini: true });

function apply(s: Settings) {
  Object.assign(settings, s);
  // app.css picks the palette from data-theme ("system" follows the OS)
  document.documentElement.dataset.theme = s.theme;
}

let started = false;

export function startSettingsSync() {
  if (started) return;
  started = true;
  Events.On(UiSettings, (ev) => apply(ev.data));
  UIService.GetSettings().then(apply);
}
