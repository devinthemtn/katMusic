// A single app-wide right-click menu. Call openMenu from an oncontextmenu
// handler; <ContextMenu /> (mounted once in FullView) draws it.

export type MenuItem =
  | { label: string; icon?: string; action: () => void; danger?: boolean; disabled?: boolean }
  | "separator";

export const menu = $state({
  open: false,
  x: 0,
  y: 0,
  title: "",
  items: [] as MenuItem[],
});

export function openMenu(e: MouseEvent, items: MenuItem[], title = "") {
  e.preventDefault();
  // drop leading, trailing and doubled separators left by optional items
  const clean = items.filter((it, i, a) => it !== "separator" || (i > 0 && i < a.length - 1 && a[i - 1] !== "separator"));
  if (!clean.length) return;
  menu.items = clean;
  menu.title = title;
  menu.x = e.clientX;
  menu.y = e.clientY;
  menu.open = true;
}

export function closeMenu() {
  menu.open = false;
}
