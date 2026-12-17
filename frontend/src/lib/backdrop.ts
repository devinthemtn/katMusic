// use:backdrop={close} on a modal's backdrop: close only on a click that
// both started and ended on the backdrop itself. A plain onclick also fires
// when a text selection dragged from an input inside the box is released
// outside it (the click goes to their common ancestor, the backdrop).
export function backdrop(node: HTMLElement, onClose: () => void) {
  let downHere = false;
  const down = (e: PointerEvent) => (downHere = e.target === node);
  const click = (e: MouseEvent) => {
    if (downHere && e.target === node) onClose();
    downHere = false;
  };
  node.addEventListener("pointerdown", down);
  node.addEventListener("click", click);
  return {
    update(fn: () => void) {
      onClose = fn;
    },
    destroy() {
      node.removeEventListener("pointerdown", down);
      node.removeEventListener("click", click);
    },
  };
}
