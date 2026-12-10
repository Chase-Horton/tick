// Drop zones shared by every screen: a day list, the backlog, and a project.
import type { ISODate, ProjectId, Task, TaskId } from './api';
import { api } from './api';
import { app } from './app.svelte';
import { listHover, type Zone } from './dnd';

export type DayTarget = { kind: 'day'; index: number } | { kind: 'child'; parent: Task };

/**
 * A day list. Dropping a task from elsewhere plans it for the day at the drop point.
 * Dropping inside reorders. Alt-dropping onto a card makes the task its subtask.
 */
export function dayZone(date: () => ISODate, list: () => Task[]): Zone<DayTarget> {
  return {
    hover(id, x, y, alt, el) {
      const h = listHover(el, id, x, y);
      if (alt && h.over) {
        const parent = list().find((t) => t.id === (h.over as HTMLElement).dataset.dragId);
        if (parent && parent.id !== id) return { target: { kind: 'child', parent }, outline: h.over };
      }
      return { target: { kind: 'day', index: h.index }, line: h.line };
    },
    drop(item, target) {
      const t = item as unknown as Task;
      if (target.kind === 'child') return app.makeChild(t, target.parent);
      const ids = list().map((x) => x.id);
      const d = date();
      if (ids.includes(t.id)) return app.reorderDay(d, ids, t.id, target.index);
      return app.plan(t, d, target.index, ids);
    },
  };
}

/** Clears `planned`. */
export const backlogZone: Zone<null> = {
  hover: (_id, _x, _y, _alt, el) => ({ target: null, outline: el }),
  drop: (item) => app.toBacklog(item as unknown as Task),
};

/** Moves a task to the top level of a project. */
export function projectZone(project: () => ProjectId): Zone<null> {
  return {
    hover: (_id, _x, _y, _alt, el) => ({ target: null, outline: el }),
    drop: (item) => app.write(() => api.move(item.id as TaskId, { project: project(), parent: null })),
  };
}
