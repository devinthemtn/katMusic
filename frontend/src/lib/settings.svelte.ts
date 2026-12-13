// User preferences (theme, mini bar, update check), kept in sync across both
// windows, and news of a newer katMusic release.
import { Events } from "@wailsio/runtime";
import { UIService } from "../../bindings/katmusic/services";
import type { Settings, UpdateInfo } from "../../bindings/katmusic/services/models";
import { UiSettings, UiUpdate } from "../../bindings/events";

// A newer release, once the daily check (or "Check now") has found one.
export const update = $state<{ info: UpdateInfo | null }>({ info: null });

export const settings = $state<Settings>({
  theme: "dark",
  miniOnTop: true,
  startInMini: false,
  animateMini: true,
  checkUpdates: true,
});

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
  Events.On(UiUpdate, (ev) => (update.info = ev.data));
  UIService.LastUpdate()
    .then((u) => {
      if (u.available) update.info = u;
    })
    .catch(() => {});
}
