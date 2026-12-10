// The one typed client for `tk serve`. Every screen goes through it.
// Shapes follow the API table and the Decisions list in docs/windows-app/DESIGN.md.
// Ids appear here only as keys. Nothing in the UI draws them.

export type ISODate = string; // YYYY-MM-DD
export type TaskId = string;
export type ProjectId = string;
export type NoteId = string;

export type Status = 'open' | 'done' | 'cancelled' | 'blocked';
export type State = 'open' | 'running' | 'done' | 'cancelled' | 'blocked' | 'red' | 'waiting';
export type Priority = 'h' | 'm' | 'l';

export interface Task {
  id: TaskId;
  title: string;
  project: ProjectId;
  project_name: string;
  hue: number;
  parent: TaskId | null;
  parent_title: string | null;
  status: Status;
  state: State;
  blocked_since: ISODate | null;
  block_reason: string | null;
  priority: Priority | null;
  due: ISODate | null;
  planned: ISODate | null;
  tags: string[];
  sequential: boolean;
  step: { n: number; of: number } | null;
  has_text: boolean;
  /** minutes */
  estimate: number | null;
  /** seconds, own sessions plus descendants */
  logged_today: number;
  logged_total: number;
  children: TaskId[];
  completed: ISODate | null;
  /** tree responses only */
  depth?: number;
  /** day responses only: seconds logged on that day */
  logged_day?: number;
  /** backlog responses only */
  urgency?: number;
  /** the linked Azure Boards card */
  az: { card: number; url: string } | null;
}

export interface Timer {
  task: Task;
  started: string; // RFC3339
  warning?: string;
}

export interface Project {
  id: ProjectId;
  name: string;
  position: number;
  hue: number;
  open: number;
  total: number;
  red: boolean;
  logged: number;
}

export interface Workload {
  logged: number;
  /** seconds */
  estimate: number;
  remaining: number;
}

export interface Day {
  date: ISODate;
  tasks: Task[];
  done: Task[];
  breadcrumbs: { task: Task; logged: number }[];
  planned: boolean;
  shutdown: boolean;
  workload: Workload;
}

export interface Days {
  today: ISODate;
  now: string;
  /** minutes */
  threshold: number;
  days: Day[];
}

export interface TaskDetail {
  task: Task;
  children: Task[];
  chain: { id: TaskId; title: string }[];
  events: { at: string; kind: string; detail: string }[];
  days: { date: ISODate; logged: number }[];
}

export interface FileText {
  text: string;
  version: string;
}

export interface Session {
  task: TaskId;
  title: string;
  project: ProjectId;
  hue: number;
  start: string;
  end: string | null;
}

export interface TimeReport {
  total: number;
  daily_avg: number;
  done: number;
  estimated: number;
  days: { date: ISODate; by_project: Record<ProjectId, number>; estimate: number }[];
  projects: {
    project: ProjectId;
    name: string;
    hue: number;
    logged: number;
    groups: { task: TaskId; title: string; logged: number }[];
  }[];
}

export interface Review {
  date: ISODate;
  worked: { task: Task; logged: number }[];
  missed: Task[];
  total: number;
  estimate: number;
  by_project: { project: ProjectId; name: string; hue: number; logged: number }[];
}

export interface Note {
  id: NoteId;
  project: ProjectId;
  title: string;
  created: string;
  updated: string;
}

export interface StreamEvent {
  seq: number;
  kind: string; // task, timer, order, day, project, file, note, ui, undo, reset
  task?: TaskId | null;
  note?: NoteId | null;
  project?: ProjectId;
  date?: ISODate;
}

export interface TaskPatch {
  title?: string;
  planned?: ISODate | null;
  due?: ISODate | string | null;
  priority?: Priority | null;
  tags?: string[];
  estimate?: number | null;
  sequential?: boolean;
}

export class ApiError extends Error {
  constructor(
    public status: number,
    public body: Record<string, unknown>,
  ) {
    super(typeof body.error === 'string' ? body.error : `tk serve answered ${status}`);
  }
}

/** A 409 from start on an unordered group, or from done on a parent with open children. */
export function childrenOf(e: unknown): Task[] | null {
  if (e instanceof ApiError && e.status === 409 && Array.isArray(e.body.children)) return e.body.children as Task[];
  return null;
}

type Fetch = typeof fetch;

export function createApi(fetchImpl: Fetch = (...a) => fetch(...a), base = '/api') {
  async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await fetchImpl(base + path, {
      method,
      headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    const text = await res.text();
    const data = text ? JSON.parse(text) : null;
    if (!res.ok) throw new ApiError(res.status, data ?? {});
    return data as T;
  }
  const q = (params: Record<string, string | number | undefined>) => {
    const s = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) if (v !== undefined && v !== '') s.set(k, String(v));
    const out = s.toString();
    return out ? '?' + out : '';
  };
  const get = <T>(p: string) => call<T>('GET', p);
  const post = <T = void>(p: string, b?: unknown) => call<T>('POST', p, b ?? {});
  const put = <T = void>(p: string, b: unknown) => call<T>('PUT', p, b);
  const patch = <T>(p: string, b: unknown) => call<T>('PATCH', p, b);
  const del = (p: string) => call<void>('DELETE', p);
  const e = encodeURIComponent;

  return {
    timer: () => get<Timer | null>('/timer'),
    start: (task: TaskId) => post<Timer>('/timer/start', { task }),
    stop: () => post('/timer/stop'),

    projects: () => get<Project[]>('/projects'),
    tree: (id: ProjectId, done = false) => get<{ project: Project; tasks: Task[] }>(`/projects/${e(id)}/tree${q({ done: done ? 1 : undefined })}`),
    createProject: (name: string) => post<Project>('/projects', { name }),
    renameProject: (id: ProjectId, name: string) => patch<Project>(`/projects/${e(id)}`, { name }),
    deleteProject: (id: ProjectId, force = false) => del(`/projects/${e(id)}${q({ force: force ? 1 : undefined })}`),
    moveProject: (id: ProjectId, position: number) => post<Project>(`/projects/${e(id)}/move`, { position }),

    search: (text: string) => get<{ tasks: Task[]; notes: Note[] }>(`/search${q({ q: text })}`),

    days: (from: ISODate, to: ISODate = from) => get<Days>(`/days${q({ from, to })}`),
    setOrder: (date: ISODate, ids: TaskId[]) => put(`/days/${date}/order`, ids),
    setDayState: (date: ISODate, s: { planned?: boolean; shutdown?: boolean }) => put(`/days/${date}/state`, s),
    review: (date: ISODate) => get<Review>(`/days/${date}/review`),

    task: (id: TaskId) => get<TaskDetail>(`/tasks/${e(id)}`),
    patch: (id: TaskId, p: TaskPatch) => patch<Task>(`/tasks/${e(id)}`, p),
    create: (t: { text: string; project?: ProjectId; parent?: TaskId; planned?: ISODate; position?: number }) => post<Task>('/tasks', t),
    move: (id: TaskId, m: { project?: ProjectId; parent?: TaskId | null; position?: number }) => post<Task>(`/tasks/${e(id)}/move`, m),
    done: (id: TaskId, cascade = false) => post<Task>(`/tasks/${e(id)}/done`, cascade ? { cascade } : {}),
    reopen: (id: TaskId) => post<Task>(`/tasks/${e(id)}/reopen`),
    block: (id: TaskId, reason: string) => post<Task>(`/tasks/${e(id)}/block`, { reason }),
    unblock: (id: TaskId) => post<Task>(`/tasks/${e(id)}/unblock`),
    remove: (id: TaskId) => del(`/tasks/${e(id)}`),
    undo: () => post('/undo'),
    titles: (ids: TaskId[]) => get<Record<TaskId, { title: string; state: State }>>(`/tasks/titles${q({ ids: ids.join(',') })}`),

    taskFile: (id: TaskId) => get<FileText>(`/tasks/${e(id)}/file`),
    saveTaskFile: (id: TaskId, f: FileText) => put<{ version: string }>(`/tasks/${e(id)}/file`, f),
    openInEditor: (id: TaskId) => post(`/tasks/${e(id)}/edit`),

    backlog: (all = false) => get<Task[]>(`/backlog${q({ all: all ? 1 : undefined })}`),
    sessions: (from: ISODate, to: ISODate = from) => get<Session[]>(`/sessions${q({ from, to })}`),
    time: (from: ISODate, to: ISODate) => get<TimeReport>(`/time${q({ from, to, group: 'project' })}`),

    notes: (project?: ProjectId) => get<Note[]>(`/notes${q({ project })}`),
    createNote: (project: ProjectId, title = '') => post<Note>('/notes', { project, title }),
    noteFile: (id: NoteId) => get<FileText>(`/notes/${e(id)}/file`),
    saveNoteFile: (id: NoteId, f: FileText) => put<{ version: string }>(`/notes/${e(id)}/file`, f),
    deleteNote: (id: NoteId) => del(`/notes/${e(id)}`),

    getUI: (key: string) => get<{ value: string | null }>(`/ui/${e(key)}`).then((r) => r.value),
    setUI: (key: string, value: string) => put(`/ui/${e(key)}`, { value }),

    /** Reads the SSE stream. Resolves when the stream ends; rejects when it cannot connect. */
    async stream(onEvent: (e: StreamEvent) => void, onOpen: () => void, signal?: AbortSignal): Promise<void> {
      const res = await fetchImpl(base + '/stream', { signal, headers: { Accept: 'text/event-stream' } });
      if (!res.ok || !res.body) throw new ApiError(res.status, {});
      onOpen();
      const reader = res.body.pipeThrough(new TextDecoderStream()).getReader();
      let buf = '';
      for (;;) {
        const { value, done } = await reader.read();
        if (done) return;
        buf += value;
        let i: number;
        while ((i = buf.indexOf('\n\n')) >= 0) {
          const frame = buf.slice(0, i);
          buf = buf.slice(i + 2);
          const data = frame
            .split('\n')
            .filter((l) => l.startsWith('data:'))
            .map((l) => l.slice(5).trimStart())
            .join('\n');
          if (data) onEvent(JSON.parse(data));
        }
      }
    },
  };
}

export type Api = ReturnType<typeof createApi>;
export const api = createApi();
