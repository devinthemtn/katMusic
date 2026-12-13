// Content fade used while the window morphs between full and mini (UIService).
import { Events } from "@wailsio/runtime";
import { UiMorph } from "../../bindings/events";

export const morph = $state({ hidden: false, instant: false });

let started = false;

export function startMorphSync(window: "main" | "mini") {
  if (started) return;
  started = true;
  Events.On(UiMorph, (ev) => {
    if (ev.data.window !== window) return;
    morph.instant = ev.data.instant;
    morph.hidden = !ev.data.visible;
  });
}
