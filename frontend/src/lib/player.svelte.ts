// Shared player state for both windows, kept in sync by events from Go.
import { Events } from "@wailsio/runtime";
import { PlayerService } from "../../bindings/katmusic/services";
import type { CastState, NowPlaying, SleepStatus } from "../../bindings/katmusic/services/models";
import type { Snapshot } from "../../bindings/katmusic/internal/queue/models";
import { CastState as CastStateEvent, PlayerError, PlayerPosition, PlayerSleep, PlayerStatus, QueueChanged } from "../../bindings/events";

export const player = $state({
  now: { path: "", paused: true, idle: true, duration: 0, volume: 80, muted: false, speed: 1, track: null, context: "" } as NowPlaying,
  pos: 0,
  duration: 0,
  queue: { tracks: [], current: -1, hasNext: false, shuffle: false, repeat: "off" } as Snapshot,
  error: "",
  notice: "",
  sleep: { active: false, atEnd: false, remaining: 0 } as SleepStatus,
  /** where playback goes: a speaker while casting */
  cast: { device: null, connecting: "" } as CastState,
});

let started = false;
let errorTimer: ReturnType<typeof setTimeout> | undefined;

/** Subscribe to Go events and load the initial state. Safe to call twice. */
export function startPlayerSync() {
  if (started) return;
  started = true;

  Events.On(PlayerStatus, (ev) => {
    player.now = ev.data;
    if (ev.data.idle) player.pos = 0;
    if (ev.data.duration) player.duration = ev.data.duration;
  });
  Events.On(PlayerPosition, (ev) => {
    player.pos = ev.data.pos;
    if (ev.data.duration) player.duration = ev.data.duration;
  });
  Events.On(QueueChanged, (ev) => {
    player.queue = ev.data;
  });
  Events.On(PlayerError, (ev) => showError(ev.data));
  Events.On(PlayerSleep, (ev) => {
    player.sleep = ev.data;
  });
  PlayerService.GetSleep().then((s) => {
    player.sleep = s;
  });
  Events.On(CastStateEvent, (ev) => {
    player.cast = ev.data;
  });
  PlayerService.GetCastState().then((c) => {
    player.cast = c;
  });

  PlayerService.GetNowPlaying().then((n) => {
    player.now = n;
    player.duration = n.duration;
  });
  PlayerService.GetPosition().then((p) => {
    player.pos = p.pos;
  });
  PlayerService.GetQueue().then((q) => {
    player.queue = q;
  });
}

export function showError(msg: unknown) {
  player.error = String(msg);
  clearTimeout(errorTimer);
  errorTimer = setTimeout(() => {
    player.error = "";
  }, 5000);
}

let noticeTimer: ReturnType<typeof setTimeout> | undefined;

/** A short neutral message, e.g. "Added to Road trip". */
export function showNotice(msg: string) {
  player.notice = msg;
  clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => {
    player.notice = "";
  }, 2500);
}

/** Run a service call and surface its error, if any, in the UI. */
export function call(p: Promise<unknown>) {
  p.catch(showError);
}

export function artURL(path: string | undefined): string {
  return path ? `/art?path=${encodeURIComponent(path)}` : "";
}

export function fmtTime(s: number): string {
  if (!isFinite(s) || s < 0) s = 0;
  s = Math.floor(s);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${m}:${sec}`;
}

export const isPlaying = () => !player.now.idle && !player.now.paused;

/** True while an audiobook is the player's context. */
export const inBook = () => !!player.now.context;
