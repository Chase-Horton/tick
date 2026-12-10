import type { Task } from './api';
import { app } from './app.svelte';

/** Applies the toolbar filter (project or tag) to a task list. */
export function visible(tasks: Task[]): Task[] {
  const { project, tag } = app.filter;
  if (!project && !tag) return tasks;
  return tasks.filter((t) => (!project || t.project === project) && (!tag || t.tags.includes(tag)));
}
