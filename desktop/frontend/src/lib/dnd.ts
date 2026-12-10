// Pointer-driven drag and drop. A draggable lifts a copy of itself that follows the
// pointer on a spring. Drop zones register a handler that turns a pointer position
// into a target and draws an insertion line or an outline. One drag runs at a time.

export interface Hover<T> {
  target: T;
  /** Insertion line, in viewport coordinates. */
  line?: { x: number; y: number; w: number };
  /** Element to outline, for "make a subtask" drops. */
  outline?: Element;
}

export interface Zone<T = unknown> {
  hover(id: string, x: number, y: number, alt: boolean, el: Element): Hover<T> | null;
  drop(item: Item, target: T): void;
}

/** What a draggable carries. Drop handlers get the item they need without a lookup. */
export interface Item {
  id: string;
}

const zones = new Map<Element, Zone>();

export function dropzone(node: HTMLElement, zone: Zone<any>) {
  zones.set(node, zone);
  node.dataset.dropzone = '';
  return {
    update(z: Zone<any>) {
      zones.set(node, z);
    },
    destroy() {
      zones.delete(node);
    },
  };
}

/**
 * The index a dragged item would take in a vertical list, and the line to draw.
 * Items are the zone's descendants with data-drag-id, minus the dragged one.
 */
export function listHover(zone: Element, id: string, x: number, y: number): { index: number; line: Hover<unknown>['line']; over: Element | null } {
  const items = [...zone.querySelectorAll<HTMLElement>('[data-drag-id]')].filter((el) => el.dataset.dragId !== id && !el.closest('[data-drag-skip]'));
  const box = zone.getBoundingClientRect();
  let index = items.length;
  let over: Element | null = null;
  for (let i = 0; i < items.length; i++) {
    const r = items[i].getBoundingClientRect();
    if (y >= r.top && y <= r.bottom) over = items[i];
    if (y < r.top + r.height / 2) {
      index = i;
      break;
    }
  }
  const ref = items[index] ?? items[index - 1];
  let lineY = box.top + 8;
  let lx = box.left + 8;
  let lw = box.width - 16;
  if (ref) {
    const r = ref.getBoundingClientRect();
    lineY = items[index] ? r.top - 4 : r.bottom + 4;
    lx = r.left;
    lw = r.width;
  }
  return { index, line: { x: lx, y: lineY, w: lw }, over };
}

let active: { item: Item; ghost: HTMLElement; source: HTMLElement; hover: Hover<unknown> | null; zone: Zone | null } | null = null;
let lineEl: HTMLElement | null = null;
let outlined: Element | null = null;

export const dragging = () => active !== null;

function ensureLine() {
  if (!lineEl) {
    lineEl = document.createElement('div');
    lineEl.className = 'drop-line';
    document.body.appendChild(lineEl);
  }
  return lineEl;
}

function paint(h: Hover<unknown> | null) {
  const line = ensureLine();
  if (h?.line) {
    line.style.display = 'block';
    line.style.transform = `translate(${h.line.x}px, ${h.line.y - 1}px)`;
    line.style.width = `${h.line.w}px`;
  } else line.style.display = 'none';
  if (outlined !== (h?.outline ?? null)) {
    outlined?.classList.remove('drop-outline');
    outlined = h?.outline ?? null;
    outlined?.classList.add('drop-outline');
  }
}

function zoneAt(x: number, y: number): [Element, Zone] | null {
  let el = document.elementFromPoint(x, y);
  while (el) {
    const z = zones.get(el);
    if (z) return [el, z];
    el = el.parentElement;
  }
  return null;
}

/** Makes an element draggable by its task id. A press without movement stays a click. */
export function draggable(node: HTMLElement, item: Item) {
  let current = item;
  node.dataset.dragId = item.id;
  const onDown = (e: PointerEvent) => {
    if (e.button !== 0 || (e.target as Element).closest('button, input, textarea, a, [data-nodrag]')) return;
    const sx = e.clientX;
    const sy = e.clientY;
    const rect = node.getBoundingClientRect();
    let started = false;
    let px = sx;
    let py = sy;
    let vx = 0;
    let vy = 0;
    let gx = rect.left;
    let gy = rect.top;
    let raf = 0;

    const spring = () => {
      // Critically damped follow, so the lifted card trails the pointer softly.
      const tx = px - (sx - rect.left);
      const ty = py - (sy - rect.top);
      vx = (vx + (tx - gx) * 0.35) * 0.55;
      vy = (vy + (ty - gy) * 0.35) * 0.55;
      gx += vx;
      gy += vy;
      if (active) active.ghost.style.transform = `translate(${gx}px, ${gy}px) rotate(${Math.max(-3, Math.min(3, vx * 0.2))}deg) scale(1.02)`;
      raf = requestAnimationFrame(spring);
    };

    const onMove = (ev: PointerEvent) => {
      px = ev.clientX;
      py = ev.clientY;
      if (!started) {
        if (Math.hypot(px - sx, py - sy) < 5) return;
        started = true;
        const ghost = node.cloneNode(true) as HTMLElement;
        ghost.classList.add('drag-ghost');
        ghost.style.width = `${rect.width}px`;
        ghost.style.height = `${rect.height}px`;
        ghost.style.transform = `translate(${gx}px, ${gy}px)`;
        document.body.appendChild(ghost);
        node.classList.add('drag-source');
        document.body.classList.add('is-dragging');
        active = { item: current, ghost, source: node, hover: null, zone: null };
        if (!matchMedia('(prefers-reduced-motion: reduce)').matches) raf = requestAnimationFrame(spring);
      }
      if (!active) return;
      if (!raf) active.ghost.style.transform = `translate(${px - (sx - rect.left)}px, ${py - (sy - rect.top)}px)`;
      const hit = zoneAt(px, py);
      active.zone = hit?.[1] ?? null;
      active.hover = hit ? hit[1].hover(current.id, px, py, ev.altKey, hit[0]) : null;
      paint(active.hover);
    };

    const end = (commit: boolean) => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
      window.removeEventListener('keydown', onKey, true);
      cancelAnimationFrame(raf);
      if (!active) return;
      const { ghost, hover, zone } = active;
      ghost.remove();
      node.classList.remove('drag-source');
      document.body.classList.remove('is-dragging');
      paint(null);
      active = null;
      if (commit && hover && zone) zone.drop(current, hover.target);
      // Swallow the click that follows a drag.
      const stop = (ce: Event) => ce.stopPropagation();
      window.addEventListener('click', stop, { capture: true, once: true });
      setTimeout(() => window.removeEventListener('click', stop, { capture: true }), 0);
    };
    const onUp = () => end(true);
    const onKey = (ke: KeyboardEvent) => {
      if (ke.key === 'Escape') {
        ke.stopPropagation();
        end(false);
      }
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    window.addEventListener('keydown', onKey, true);
  };
  node.addEventListener('pointerdown', onDown);
  return {
    update(next: Item) {
      current = next;
      node.dataset.dragId = next.id;
    },
    destroy() {
      node.removeEventListener('pointerdown', onDown);
    },
  };
}
