// The one place that talks to the server.
//
// Two kinds of call live here and they are not the same thing: PocketBase's own
// record API for structure, and Bubble's routes for everything the rules cannot
// express — the board, documents, the tree, search, assets. Both are the same
// origin (vite proxies in development), so nothing here deals with CORS.

import { i18n } from './i18n';
import { named } from './people';

export type Lifecycle = 'hot' | 'dormant' | 'rip' | 'closed';

export type Heat = {
  lifecycle: Lifecycle;
  score: number;
  reason: string;
  code: string;
  args?: Record<string, string>;
};

export type ThreadHeat = {
  id: string;
  seq: number;
  /** de qué workspace es esta fila. Redundante en el board de uno, y lo único
   *  que la hace abrible en el board de todos: la dirección se hace del slug de
   *  su workspace y del seq. */
  workspace: string;
  name: string;
  bubble?: string;
  heat: Heat;
  pulse: boolean;
  /** the group of its state; empty when it has none. Decides which verbs it offers. */
  state_group?: State['group'];
  /** who has it */
  assignees?: string[];
  /** when anything last happened to it, RFC3339 — the row says it in words */
  at?: string;
  /** los tags del frontmatter de su documento, en el orden escrito */
  tags?: string[];
  /** palabras de su Markdown (documento y páginas, sin frontmatter) */
  words?: number;
  /** páginas de su carpeta e imágenes que cita */
  files?: number;
  /** su PROPIA prioridad (P1…P4), separada de la de su burbuja */
  priority?: string;
  /** su paso en la secuencia del departamento; 0 o ausente, fuera de ella */
  sequence?: number;
  /** su lugar en la línea viva de todo el departamento: 1 = ahora; 0 si no
   *  está en la secuencia o ya terminó */
  step?: number;
  /** cuándo vence ESTA pieza, un día. Independiente del plazo de su burbuja:
   *  aquél es el compromiso, éste es cómo se reparte. */
  due_date?: string;
  /** furia de IA: sólo con la función encendida y si alguna regla disparó */
  fury?: Fury;
};

/** Lo que pasa en una fecha y no es trabajo: una junta, un cierre, una visita.
 *
 *  No es un hilo a propósito: un hilo se completa, produce evidencia y calienta,
 *  y una junta semanal que renaciera como hilo mantendría una burbuja 🔥 para
 *  siempre sin que nadie trabajara. */
export type CalendarEvent = {
  id: string;
  name: string;
  /** cuándo es la PRIMERA; las siguientes se calculan */
  start: string;
  /** vacío es «no se repite» */
  repeat?: '' | 'daily' | 'weekly' | 'biweekly' | 'monthly';
  notes?: string;
  team?: string;
};

/** Qué acepta el servidor: cuánto cabe en cada campo y qué se puede subir.
 *
 *  Del esquema, en cada petición, y no de una copia en el navegador: dos listas
 *  se separan, y la que se queda atrás dice «cabe» o «no se admite» sobre algo
 *  que el servidor contesta al revés. */
export type Limits = {
  /** `colección.campo` → caracteres */
  fields: Record<string, number>;
  /** extensiones que entran en `assets/`, con el punto */
  accept: string[];
  /** el tope por archivo, en bytes */
  bytes: number;
};

/** Una fila de una de las columnas laterales de la secuencia: lo justo para
 *  dibujar la misma tarjeta que el kanban. Sin calor — una fila de esas
 *  columnas ya dice lo único que hace falta saber de ella. */
export type QueueCard = {
  id: string;
  seq?: number;
  workspace: string;
  name: string;
  bubble?: string;
  priority?: string;
  due_date?: string;
  created: string;
  /** quién la tiene: asignados de un hilo, responsables de un módulo */
  people?: string[];
};

export type QueuePage = {
  items: QueueCard[];
  page: number;
  /** hay otra página detrás. No un total: contarlo todo para pintar un botón
   *  es una consulta cara por una respuesta que se saca pidiendo uno de más. */
  more: boolean;
};

export type BubbleHeat = {
  id: string;
  workspace: string;
  name: string;
  /** para qué sirve este cuerpo de trabajo */
  objective?: string;
  /** derivada de impacto × urgencia. Nunca mezclada con la banda: una dice si
   *  la realidad está cambiando, la otra cuánto importa que cambie. */
  priority?: string;
  /** who is accountable. Plural: the 🪦 band asks whether ANYBODY is. */
  owners?: string[];
  outcome?: string;
  closed: boolean;
  /** how it ended, if it did */
  closure?: string;
  /** when it last produced anything, RFC3339 — what the cycle bar measures */
  warm_at?: string;
  /** su paso en la línea de MÓDULOS, que es otra que la de los hilos: aquélla
   *  ordena piezas y ésta cuerpos de trabajo. 0 o ausente, fuera de ella. */
  sequence?: number;
  due_date?: string;
  heat: Heat;
  /** furia de IA: la suya y la de sus hilos abiertos, la más grave */
  fury?: Fury;
};

/** Furia de IA (internal/fury): un nivel de 1 a 3 y las reglas que dispararon.
 *  Se calcula sola; no cambia el calor ni el orden. */
export type FuryLevel = { level: number; name: string; emoji: string; color: string; blink: boolean };
export type FuryReason = { rule: string; level: number; text: string; thread?: string; thread_name?: string };
export type Fury = FuryLevel & { reasons: FuryReason[] };

/** El catálogo de reglas que edita el lead global. */
export type FuryRules = {
  inflated: { on: boolean; threads: number; words: number; active_days: number; age_days: number; level: number; double_level: number };
  overdue: { on: boolean; level: number; late_days: number; late_level: number };
  forgotten: { on: boolean; dormant_level: number; rip_level: number };
  ownerless: { on: boolean; level: number };
};
export type FuryHook = { url: string; has_secret: boolean; last_status: string; last_at: string; last_sent: number };
/** Un destino al que Bubble avisa lo que pasa (integraciones como cuby.work). */
export type Webhook = {
  id: string; name: string; url: string; events: string[]; active: boolean;
  /** el correo de la cuenta cuya actividad no se le avisa (la de la integración) */
  skip_actor: string; has_secret: boolean;
  last_status: string; last_at: string; pending: number; dead: number;
};
export type WebhookEdit = { name?: string; url?: string; events?: string[]; active?: boolean; skip_actor?: string };
export type FuryPreview = {
  counts: { thread: number; bubble: number };
  /** cuántas hay en cada nivel, del 0 al 3 */
  levels: number[];
  items: { kind: 'thread' | 'bubble'; id: string; name: string; workspace: string; seq?: number; fury: Fury }[];
};

export type Board = {
  /** el workspace del board, o «» cuando el board es TODOS */
  workspace: string;
  at: string;
  tuning: Record<string, number | boolean>;
  /** de qué se compuso este board. Siempre viene, y en el board de un
   *  workspace trae ese solo: un cliente que tenga que distinguir «campo
   *  ausente» de «lista vacía» es un cliente con dos formas que atender. */
  workspaces: BoardWorkspace[];
  bubbles: BubbleHeat[];
  threads: ThreadHeat[];
  /** relaciones declaradas entre hilos de este board y del mismo equipo: las
   *  aristas de la vista Blobs. Un servidor viejo no las manda. */
  links?: BoardLink[];
};

/** Una relación entre dos hilos. `dependency` va de lo que se hace antes a lo
 *  que espera; `related` no tiene sentido. */
export type BoardLink = { from: string; to: string; kind: 'dependency' | 'related' };

/** Lo justo de un workspace para etiquetar una fila y para construir la
 *  dirección que la abre. */
export type BoardWorkspace = { id: string; slug: string; name: string; team?: string; team_name?: string };

export type Workspace = { id: string; name: string; slug: string; team?: string };

/** A team's thread template: a named starting document. */
export type ThreadTemplate = { id: string; name: string; body: string; is_default: boolean; position: number };

/** Un equipo: un CONTEXTO con sus proyectos, objetivos, secuencia, calendario,
 *  inbox y canal. `role` es el tuyo; `implicit`, que lo eres por ser lead
 *  global. Uno `personal` sólo lo ve quien está en él. */
export type Team = {
  id: string;
  name: string;
  personal: boolean;
  owner?: string;
  role: 'lead' | 'member';
  implicit?: boolean;
  members?: { user: string; name: string; role: 'lead' | 'member'; global?: boolean }[];
  /** lo que el equipo decide de cada función: 'on', 'off' o '' (hereda la del
   *  departamento). Un servidor viejo no lo manda. */
  features?: Partial<Record<TeamFeatureKey, TeamFeatureValue>>;
  /** length of the team's iteration in weeks; 0 is none */
  iteration_weeks?: number;
  /** the day the first iteration started (YYYY-MM-DD) */
  iteration_start?: string;
};

/** Durations of one metric, in hours. */
export type FlowSummary = { n: number; median_hours: number; p85_hours: number; max_hours: number };

/** One iteration, measured from the flow log. */
export type FlowIteration = {
  start: string;
  end: string;
  plan: string[];
  interruptions: string[];
  completed: string[];
  cycle_time: FlowSummary;
  active_age: FlowSummary;
  review_wait: FlowSummary;
  rework: number;
  reopened: number;
  failed_deployments: number;
};

export type TeamFlow = {
  team: string;
  iteration_weeks: number;
  iteration_start?: string;
  /** newest first; the first is the current iteration */
  iterations: FlowIteration[];
  threads: Record<string, { name: string; seq: number; workspace: string }>;
};

/** Las funciones que un equipo puede decidir por su cuenta. */
export type TeamFeatureKey = 'sequence' | 'roadmap' | 'code' | 'artifacts' | 'inventory' | 'fury' | 'grillme';
export type TeamFeatureValue = 'on' | 'off' | '';


/** Una burbuja como fila: lo que el planeador organiza. */
export type BubbleRecord = {
  id: string;
  workspace: string;
  name: string;
  outcome?: string;
  owners?: string[];
  objective?: string;
  impact?: string;
  urgency?: string;
  /** cuándo tiene que estar este cuerpo de trabajo. Es de la burbuja y no de sus
   *  threads: el plazo lo decide quien orquesta. */
  due_date?: string;
  closed_at?: string;
  closure?: string;
  /** cuándo nació. Lo pone el servidor, y es lo que la tarjeta cuenta como edad */
  created?: string;
  /** el cuaderno del plan, en markdown. El outcome es el contrato de una frase;
   *  esto es lo largo, con sus diagramas e imágenes. */
  brief?: string;
};

/** A column of the planner's board: the workflow the workspace defined. */
export type State = {
  id: string;
  name: string;
  group: 'backlog' | 'unstarted' | 'started' | 'review' | 'completed' | 'cancelled';
  position: number;
  is_default: boolean;
};

/** A thread as the planner reads it — the record, not the board's heat view. */
export type ThreadRecord = {
  id: string;
  seq: number;
  name: string;
  workspace: string;
  bubble?: string;
  state?: string;
  completed_at?: string;
  /** su propia prioridad, P1…P4 */
  priority?: string;
  /** su paso en la secuencia del departamento */
  sequence?: number;
  assignees?: string[];
};

export type Objective = {
  id: string;
  team?: string;
  name: string;
  outcome?: string;
  due_date?: string;
  position?: number;
  closed_at?: string;
};

export type InboxItem = {
  id: string;
  note: string;
  /** lo que se entendió de la captura, en markdown. En la base y no en el árbol
   *  de un workspace: una nota todavía no tiene workspace, y no tenerlo es
   *  justo lo que la hace una nota y no trabajo. */
  body?: string;
  captured_by: string;
  thread?: string;
  /** la burbuja en la que se convirtió al triarse. Queda apuntando en vez de
   *  borrarse: su cuerpo y sus imágenes siguen siendo de algún sitio. */
  bubble?: string;
  created: string;
  /** por qué canal entró (`whatsapp`), si no se escribió en la app */
  source?: string;
  /** quién la mandó por ese canal, como lo dice el canal */
  source_from?: string;
  /** el equipo, el contexto en el que nació */
  team?: string;
};

/** Cómo está un canal del inbox. `extra` es lo propio de cada canal. */
export type ChannelStatus = {
  kind: string;
  enabled: boolean;
  state: 'disabled' | 'unlinked' | 'pairing' | 'connecting' | 'connected' | 'error';
  detail?: string;
  extra?: Record<string, unknown>;
};
/** Qué corre aquí, y si hay algo más nuevo. `boot` dice si esta instancia
 *  puede actualizarse sola: una lanzada con `serve` a mano no tiene quién
 *  deshaga una actualización que no arranca, y por eso no se le ofrece. */
export type Version = { version: string; latest: string; stale: boolean; boot: boolean };

export type Person = {
  id: string;
  email: string;
  display_name?: string;
  role?: string;
  /** nombre del archivo en el propio registro; la URL la arma `avatarUrl` */
  avatar?: string;
  created?: string;
};

/** Qué partes del producto tiene encendidas el departamento. Una fila. */
export type Features = { id: string; sequence: boolean; roadmap?: boolean; /** furia de IA */ fury?: boolean; /** Mi espacio; sin la columna (servidor viejo) cuenta como encendido */ space?: boolean; /** linked repos, GitHub, BW-n */ code?: boolean; /** grills and ephemeral markdown */ artifacts?: boolean; inventory?: boolean; /** server-side AI planning */ grillme?: boolean; /** the instance's language */ language?: 'en' | 'es'; updated?: string };

/** Lo que una persona eligió y tiene que seguirla entre dispositivos.
 *
 *  Casi todo lo de vista se queda en `localStorage` (ver `lib/filters.svelte`):
 *  esto es sólo para lo que no puede. Un saco, no un esquema — nadie lo
 *  consulta ni lo filtra, sólo su dueña lo lee y lo escribe. */
export type Prefs = {
  /** the UI language this person chose; absent follows the instance */
  language?: 'en' | 'es' | '';
  /** cómo ve el planeador: por módulos (burbujas) o por tareas (hilos) */
  planner?: 'bubbles' | 'tasks';
  /** Accesos personales a hilos; no alteran calor, prioridad ni secuencia. */
  thread_pins?: string[];
  project_colors?: Record<string,string>;
  /** el equipo en el que se está trabajando; el servidor lo usa como equipo
   *  por defecto, también para la IA */
  team?: string;
  /** qué forma tiene el tablero: la línea de ejecución o el kanban. Sólo
   *  significa algo con la función de secuencia encendida. */
  view?: 'sequence' | 'pool';
  /** el día en que empieza la semana (`Date.getDay()`: 0 domingo … 6 sábado);
   *  sin él, el lunes */
  week_start?: number;
  /** cuándo vio (o saltó) la bienvenida; sin él, se le abre al entrar */
  onboarded_at?: string;
};

/** De quién es un AGENTS.md: de quien planea (el lead) o de quien opera. */
export type AgentsRole = 'planner' | 'operators';

/** Una versión de un AGENTS.md. Cada guardado es una fila nueva. */
export type AgentsVersion = {
  id: string;
  role: AgentsRole;
  content: string;
  author: string;
  authorName?: string;
  created: string;
};

/** La calibración de la flotabilidad: una sola fila para todo el departamento. */
export type Tuning = {
  id: string;
  cycle_hours: number;
  dormant_cycles: number;
  decay_cycles: number;
  grace_cycles: number;
  ownerless_is_rip: boolean;
  /** a cuántos días de su último movimiento se borra un artefacto temporal
   *  no fijado; sin valor (o 0), 30 */
  artifact_days?: number;
  updated?: string;
};

/** One person's place in one workspace. `id` is the MEMBERSHIP's — that is what
 *  a role change or a removal edits — and `user` is the person's. */
export type Member = {
  id: string;
  user: string;
  name: string;
  role: 'lead' | 'member';
  /** la persona está borrada: su membresía se conserva para restaurarla */
  deleted?: boolean;
  /** la URL de su avatar, o vacío */
  avatar?: string;
};

/** Lo que alguien dijo en un thread. El cuerpo es markdown: lo renderiza el
 *  mismo servidor que el documento, porque dos renderers coinciden hasta que
 *  dejan de hacerlo. */
export type Comment = {
  id: string;
  thread: string;
  author: string;
  name: string;
  /** la URL de su avatar, o vacío */
  avatar: string;
  body: string;
  created: string;
  mine: boolean;
};

/** El inventario: dónde vive lo que hace funcionar todo esto. No es trabajo y no
 *  calienta nada; es lo primero que alguien busca a las tres de la mañana. */
/** Un repositorio de código asociado al workspace. `name` puede venir vacío:
 *  entonces lo dice la URL, que es como se llama un repositorio en voz alta. */
export type Repo = { id: string; workspace: string; url: string; name?: string; hooked?: boolean };

export type InvGroup = {
  id: string;
  name: string;
  note?: string;
  /** el slug de la pieza que lo representa — `computer`, `key`, `servidor`… */
  art?: string;
  image?: string;
  /** cuántas cosas hay dentro — la galería lo dice sin abrir el grupo */
  items?: number;
  position?: number;
};

export type InvItem = {
  id: string;
  group: string;
  name: string;
  art?: string;
  provider?: string;
  url?: string;
  /** el enlace a la bóveda. NUNCA la contraseña. */
  vault?: string;
  notes?: string;
  renews_at?: string;
  cost?: string;
  image?: string;
  position?: number;
};

export type Doc = {
  workspace: string;
  path: string;
  thread?: string;
  hash: string;
  /** the markdown — the record, and what an `edits` quote must match */
  content: string;
  /** the same text rendered by the SERVER, so every surface shows one thing */
  html: string;
  done: number;
};

/** Cuánto se escribió en un archivo dentro de una ventana. Sumado y quitado por
 *  separado: «+120 −4» y «+124 −8» son dos tardes distintas, y un neto las
 *  esconde. */
export type Churn = { path: string; added: number; removed: number };

export type Entry = {
  path: string;
  name: string;
  title?: string;
  dir: boolean;
  area?: 'thread' | 'doc' | 'asset';
  size?: number;
};

const TOKEN = 'bubble.token';

/**
 * A failed call, with the status kept.
 *
 * The status is what tells a caller WHICH failure this is: 409 means somebody
 * wrote first and the honest answer is to offer a reload, not to show the
 * sentence and lose the edit. Matching on the message would work until the
 * message is reworded.
 */
export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
    this.name = 'ApiError';
  }

  get conflict() {
    return this.status === 409;
  }
}

/** Un token de agente, tal como lo enseña el servidor: nunca la huella. */
export type AgentToken = {
  id: string;
  owner: string;
  name: string;
  prefix: string;
  expires_at: string;
  last_used_at: string;
  revoked_at: string;
  created: string;
  /** sólo en la respuesta de crear: la única vez que sale */
  token?: string;
  // Lo que el servidor ve que tiene este agente. Vacío si nunca lo vio, o si
  // el servidor es anterior a esto.
  /** `clientInfo` de su último initialize: «claude-code 2.1.2» */
  client?: string;
  /** la cabecera X-Bubble-Connect: con qué sección se instaló */
  connect_version?: string;
  /** la última release de agents_md que se le entregó, de qué rol y cuándo */
  release_read?: string;
  release_role?: string;
  release_read_at?: string;
};

/** Las releases vigentes: la de `agents_md` por rol y la de la sección que
 *  instala el prompt de conexión. Huellas del texto. */
export type AgentReleases = { operators?: string; planner?: string; connect?: string };

/** Una persona vista desde la gestión de usuarios. */
export type PersonAdmin = Person & { deleted_at?: string; /** cuándo el job purgó sus datos personales */ purged_at?: string };

/** La URL del avatar de una persona, o vacío. `thumb` pide una de las
 *  miniaturas que declara la migración (`64x64`, `160x160`). */
export function avatarUrl(p: Pick<Person, 'id' | 'avatar'> | null | undefined, thumb = '') {
  if (!p?.avatar) return '';
  const q = thumb ? `?thumb=${thumb}` : '';
  return `/api/files/users/${p.id}/${encodeURIComponent(p.avatar)}${q}`;
}

/** Ephemeral artifacts: thinking before the work exists. A grill is the first kind. */
export interface ArtifactAnswer {
  verdict: 'accepted' | 'override';
  text?: string;
  via: 'app' | 'harness';
  at?: string;
  /** rendered by the server (same engine as a thread) */
  html?: string;
}
export interface ArtifactQuestion {
  id: string;
  round: number;
  title: string;
  body: string;
  choices?: string[];
  recommendation: string;
  depends_on?: string[];
  answer?: ArtifactAnswer;
  state: 'answered' | 'frontier' | 'blocked';
  body_html?: string;
  recommendation_html?: string;
}
export interface ArtifactEntry {
  seq: number;
  type: string;
  data: Record<string, unknown>;
  author?: string;
  via?: string;
  at?: string;
  html?: string;
}
export interface Artifact {
  id: string;
  kind: string;
  title: string;
  status: 'open' | 'handed_off';
  pinned: boolean;
  inbox_item: string;
  creator: string;
  touched_at: string;
  expires_at?: string;
  live: boolean;
  /** an agent is blocked right now, waiting for these answers */
  watched: boolean;
  url?: string;
  total: number;
  answered: number;
  waiting: number;
  questions?: ArtifactQuestion[];
  entries?: ArtifactEntry[];
  document?: { filename: string; seq: number; markdown?: string; html?: string };
}
export interface AgentStatus {
  live: boolean;
  last_used_at: string;
}

/** Lo que se le dice a la IA (pantalla Prompts). */
export interface PersonalNote {id:string;owner:string;workspace:string;title:string;body:string;color:string;updated:string;x:number;y:number;w:number;h:number;}
export interface PersonalAsset {id:string;collectionId:string;owner:string;workspace:string;note:string;name:string;file:string;}

export interface PromptInfo {
  key: string;
  title: string;
  group: 'agentes' | 'sistema' | 'tools';
  hint: string;
  edited: boolean;
  /** el original del binario cambió desde que se escribió la versión vigente */
  stale: boolean;
  updated?: string;
  author?: string;
  editable: boolean;
  content?: string;
  original?: string;
}

class Api {
  token = localStorage.getItem(TOKEN) ?? '';
  me: Person | null = null;

  private async call<T>(path: string, init: RequestInit = {}): Promise<T> {
    const headers = new Headers(init.headers);
    if (this.token) headers.set('Authorization', this.token);
    // The language the person reads: the server answers in it.
    headers.set('X-Bubble-Lang', i18n.lang);
    // FormData carries its own multipart boundary in the Content-Type. Setting
    // JSON over it produces a body the server cannot parse and an error that
    // blames the upload.
    if (init.body && !(init.body instanceof FormData) && !headers.has('Content-Type')) {
      headers.set('Content-Type', 'application/json');
    }
    const res = await fetch(path, { ...init, headers });
    const text = await res.text();
    let body: any = null;
    try {
      body = text ? JSON.parse(text) : null;
    } catch {
      body = text;
    }
    if (!res.ok) {
      // The server's own sentence is almost always the useful one — "quote more
      // of it", "the document changed since you read it". Do not replace it.
      //
      // Pero en un rechazo de validación esa frase es sólo «Failed to update
      // record.», y lo que dice QUÉ campo y POR QUÉ viene aparte, en `data`. Sin
      // ello, un texto que no cabía se leía como un fallo sin causa.
      const fields = body?.data && typeof body.data === 'object'
        ? Object.entries(body.data as Record<string, { message?: string }>)
            .filter(([, v]) => v && typeof v === 'object' && v.message)
            .map(([k, v]) => `${k}: ${v.message}`)
        : [];
      const said = body?.message || res.statusText || `HTTP ${res.status}`;
      const err = new ApiError(fields.length ? `${said} ${fields.join('; ')}` : said, res.status);
      throw err;
    }
    return body as T;
  }

  get signedIn() {
    return !!this.token;
  }

  async signIn(identity: string, password: string) {
    const out = await this.call<{ token: string; record: Person }>(
      '/api/collections/users/auth-with-password',
      { method: 'POST', body: JSON.stringify({ identity, password }) },
    );
    this.token = out.token;
    this.me = out.record;
    localStorage.setItem(TOKEN, out.token);
    return out.record;
  }

  signOut() {
    this.token = '';
    this.me = null;
    localStorage.removeItem(TOKEN);
  }

  async refresh(): Promise<Person | null> {
    if (!this.token) return null;
    try {
      const out = await this.call<{ token: string; record: Person }>(
        '/api/collections/users/auth-refresh',
        { method: 'POST' },
      );
      this.token = out.token;
      this.me = out.record;
      localStorage.setItem(TOKEN, out.token);
      return out.record;
    } catch {
      this.signOut();
      return null;
    }
  }

  async workspaces() {
    const out = await this.call<{ items: Workspace[] }>(
      '/api/collections/workspaces/records?perPage=200&sort=name',
    );
    return out.items;
  }

  createWorkspace(name: string, slug: string, team = '') {
    return this.call<Workspace>('/api/collections/workspaces/records', {
      method: 'POST',
      body: JSON.stringify({ name, slug, team }),
    });
  }

  /** Mover un proyecto de equipo: un lead global que lidere los dos. */
  moveWorkspace(id: string, team: string) {
    return this.update<Workspace>('workspaces', id, { team });
  }

  // ---- equipos ----

  teams() {
    return this.call<{ teams: Team[]; default: string }>('/api/teams');
  }
  createTeam(name: string) {
    return this.call<{ id: string; name: string }>('/api/teams', { method: 'POST', body: JSON.stringify({ name }) });
  }
  createPersonalTeam(name = '') {
    return this.call<{ id: string; name: string }>('/api/teams/personal', { method: 'POST', body: JSON.stringify({ name }) });
  }
  renameTeam(id: string, name: string) {
    return this.call<{ id: string; name: string }>(`/api/teams/${id}`, { method: 'PATCH', body: JSON.stringify({ name }) });
  }
  setTeamIteration(id: string, weeks: number, start: string) {
    return this.call<{ id: string }>(`/api/teams/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ iteration_weeks: weeks, iteration_start: start }),
    });
  }
  async teamTemplates(team: string) {
    return (await this.call<{ templates: ThreadTemplate[] }>(`/api/teams/${team}/templates`)).templates;
  }
  saveTemplate(team: string, id: string, t: { name: string; body: string; is_default: boolean }) {
    return id
      ? this.call<ThreadTemplate>(`/api/templates/${id}`, { method: 'PATCH', body: JSON.stringify(t) })
      : this.call<ThreadTemplate>(`/api/teams/${team}/templates`, { method: 'POST', body: JSON.stringify(t) });
  }
  deleteTemplate(id: string) {
    return this.call<unknown>(`/api/templates/${id}`, { method: 'DELETE' });
  }
  teamFlow(id: string, n = 6) {
    return this.call<TeamFlow>(`/api/teams/${id}/flow?n=${n}`);
  }
  deleteTeam(id: string) {
    return this.call<unknown>(`/api/teams/${id}`, { method: 'DELETE' });
  }
  setTeamMember(team: string, user: string, role: 'lead' | 'member') {
    return this.call<{ members: Team['members'] }>(`/api/teams/${team}/members`, { method: 'POST', body: JSON.stringify({ user, role }) });
  }
  removeTeamMember(team: string, user: string) {
    return this.call<{ members: Team['members'] }>(`/api/teams/${team}/members/${user}`, { method: 'DELETE' });
  }

  /** Lo que un equipo decide de una función; '' vuelve a heredar. */
  setTeamFeature(team: string, key: TeamFeatureKey, value: TeamFeatureValue) {
    return this.call<{ features: Team['features'] }>(`/api/teams/${team}/features`, {
      method: 'POST',
      body: JSON.stringify({ key, value }),
    });
  }

  renameWorkspace(id: string, name: string) {
    return this.call<Workspace>(`/api/collections/workspaces/records/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ name }),
    });
  }

  // The slug is NOT renamed with it. It is the workspace's address on disk —
  // the repository's directory — and a name people change on a Tuesday must not
  // move a git repo.
  deleteWorkspace(id: string) {
    return this.call<unknown>(`/api/collections/workspaces/records/${id}`, { method: 'DELETE' });
  }

  /** `template`: a team template's name, or 'none'; absent uses the team's default. */
  createThread(fields: { workspace: string; bubble?: string; name: string; template?: string }) {
    return this.call<{ id: string; seq: number }>('/api/collections/threads/records', {
      method: 'POST',
      body: JSON.stringify(fields),
    });
  }

  deleteBubble(id: string) {
    return this.call<unknown>(`/api/collections/bubbles/records/${id}`, { method: 'DELETE' });
  }

  deleteThread(id: string) {
    return this.call<unknown>(`/api/collections/threads/records/${id}`, { method: 'DELETE' });
  }

  createBubble(fields: { workspace: string; name: string; outcome?: string }) {
    return this.call<{ id: string }>('/api/collections/bubbles/records', {
      method: 'POST',
      body: JSON.stringify(fields),
    });
  }

  // ---- the planner ---------------------------------------------------------
  //
  // Plain record calls: the planner reads and writes the same collections the
  // board does, and every rule that guards them is the server's. What is NOT
  // here is a card: the kanban's columns are `states` and what moves across
  // them is a thread.
  states(workspace: string) {
    return this.list<State>('states', workspace, 'position,name');
  }

  threads(workspace: string) {
    return this.list<ThreadRecord>('threads', workspace, '-created');
  }

  /** Every thread this person can see, across every workspace. What the
   *  department's planner is looking at; the rules decide what "can see" means
   *  and the global lead's includes everything. */
  async allThreads() {
    const out = await this.call<{ items: ThreadRecord[] }>(
      '/api/collections/threads/records?perPage=500&sort=-created',
    );
    return out.items;
  }

  /** …y las prioridades derivadas de sus BURBUJAS, del mismo alcance.
   *
   *  De la burbuja y no del thread: un objetivo y una prioridad describen un
   *  cuerpo de trabajo, y quien los decide es quien orquesta. El operador ya
   *  tiene su forma de ordenarse el día dentro de una burbuja. */
  async allPriorities() {
    const out = await this.call<{ items: { id: string; priority: string }[] }>(
      '/api/collections/bubble_priority/records?perPage=500',
    );
    return out.items;
  }

  /** El brief de una burbuja: lo que el planeador escribió de qué trata. El
   *  board no lo trae —es largo, con diagramas, y el board se pide entero en
   *  cada cambio— así que se lee cuando alguien lo abre. */
  async bubbleBrief(id: string) {
    const out = await this.call<{ brief?: string }>(
      `/api/collections/bubbles/records/${id}?fields=brief`,
    );
    return out.brief ?? '';
  }

  /** Las burbujas que alcanzas, de todos tus workspaces: es lo que el planeador
   *  organiza. */
  async allBubbles() {
    const out = await this.call<{ items: BubbleRecord[] }>(
      '/api/collections/bubbles/records?perPage=500&sort=name',
    );
    return out.items;
  }

  // No workspace: the plan belongs to the DEPARTMENT. Everybody signed in reads
  // it, the global lead shapes it, and a thread from any project can hang from
  // any objective — which is what makes the objective worth stating.
  async objectives() {
    const out = await this.call<{ items: Objective[] }>(
      '/api/collections/objectives/records?perPage=500&sort=position,created',
    );
    return out.items;
  }

  /** Who works HERE: the workspace's roster, membership row and all.
   *
   *  Read from `memberships` rather than from `users` on purpose. Everybody
   *  signed in can list people — that is what makes inviting possible — but the
   *  question a workspace asks is not "who exists", it is "who is in this", and
   *  that is a membership. The row's own id comes back because changing a role
   *  or removing somebody edits THE MEMBERSHIP, not the person. */
  async members(workspace: string): Promise<Member[]> {
    const out = await this.call<{
      items: {
        id: string;
        user: string;
        role: 'lead' | 'member';
        expand?: { user?: { display_name?: string; email?: string; deleted_at?: string; avatar?: string } };
      }[];
    }>(
      `/api/collections/memberships/records?perPage=200&expand=user` +
        `&filter=${encodeURIComponent(`workspace='${workspace}'`)}`,
    );
    return out.items.map((m) => ({
      id: m.id,
      user: m.user,
      role: m.role,
      // `display_name` no es obligatorio, y PocketBase OCULTA el correo de otra
      // persona salvo que ella lo haya hecho visible — así que el correo es un
      // segundo intento, no el respaldo. Lo último es decirlo, no imprimir un id.
      name: named(m.expand?.user, 'sin nombre'),
      deleted: !!m.expand?.user?.deleted_at,
      avatar: avatarUrl({ id: m.user, avatar: m.expand?.user?.avatar }, '64x64'),
    }));
  }

  /** The same roster, shaped for a field that only needs to name a person. */
  async roster(workspace: string) {
    const rows = await this.members(workspace);
    // Sin las personas borradas: su membresía se conserva para poder
    // restaurarlas, pero no se pone a cargo a quien ya no puede entrar.
    return rows.filter((m) => !m.deleted).map((m) => ({ id: m.user, name: m.name, avatar: m.avatar ?? '' }));
  }

  // ---- ajustes ------------------------------------------------------------

  /** La calibración. Una fila, sembrada por la migración: la lee cualquiera
   *  con sesión y sólo la cambia el lead global. */
  async tuning(): Promise<Tuning> {
    const out = await this.call<{ items: Tuning[] }>('/api/collections/tuning/records?perPage=1');
    if (!out.items[0]) throw new Error('no hay calibración: falta la fila de tuning');
    return out.items[0];
  }

  setTuning(id: string, fields: Partial<Omit<Tuning, 'id' | 'updated'>>) {
    return this.update<Tuning>('tuning', id, fields);
  }

  // ---- canales del inbox (lead global) ----

  // Cada equipo tiene su canal: `team` dice cuál (vacío: el equipo por defecto).
  channels(team = '') {
    return this.call<ChannelStatus[]>(`/api/channels?team=${encodeURIComponent(team)}`);
  }

  setChannel(kind: string, on: boolean, team = '') {
    return this.call<ChannelStatus>(`/api/channels/${kind}/${on ? 'enable' : 'disable'}?team=${encodeURIComponent(team)}`, { method: 'POST' });
  }

  /** Lo propio de un canal: vincular, elegir grupo, desvincular… */
  channelAction<T = ChannelStatus>(kind: string, action: string, body: Record<string, unknown> = {}, team = '') {
    return this.call<T>(`/api/channels/${kind}/${action}?team=${encodeURIComponent(team)}`, { method: 'POST', body: JSON.stringify(body) });
  }

  /** El QR vigente de un canal que se está vinculando, como URL de blob. La
   *  ruta exige sesión y un `<img>` no manda cabeceras. Vacío si no hay. */
  async channelQR(kind: string, team = ''): Promise<string> {
    const res = await fetch(`/api/channels/${kind}/qr.png?t=${Date.now()}&team=${encodeURIComponent(team)}`, {
      headers: this.token ? { Authorization: this.token } : {},
    });
    return res.ok ? URL.createObjectURL(await res.blob()) : '';
  }

  /** Las funciones encendidas. Sin fila, todo apagado: una pantalla que enseña
   *  algo que el servidor no tiene encendido es una promesa rota. */
  async features(): Promise<Features> {
    try {
      const out = await this.call<{ items: Features[] }>('/api/collections/features/records?perPage=1');
      return out.items[0] ?? { id: '', sequence: false };
    } catch {
      return { id: '', sequence: false };
    }
  }

  setFeatures(id: string, fields: Partial<Omit<Features, 'id' | 'updated'>>) {
    return this.update<Features>('features', id, fields);
  }

  // ---- las preferencias de quien mira ----
  //
  // La fila nace la primera vez que se guarda algo, no al entrar: alguien que
  // nunca cambió nada no necesita una fila que diga que no cambió nada. Por eso
  // leer sin fila devuelve `{}` y no es un error.

  /** El id de mi fila, cacheado para no preguntarlo en cada guardado. */
  private prefWrite: Promise<void> = Promise.resolve();

  /** Una página de una de las dos columnas laterales de la secuencia.
   *
   *  Paginado de verdad y no un recorte en el cliente: lo terminado de un
   *  departamento crece sin techo, y `/api/board` compone el conjunto ENTERO
   *  para poder clasificarlo por calor. Esa respuesta es la correcta para un
   *  tablero que se lee de un vistazo, y la equivocada para una lista que se
   *  recorre. */
  queue(opts: {
    kind: 'threads' | 'bubbles';
    state: 'open' | 'done';
    page?: number;
    /** sólo los proyectos de este equipo: la secuencia es de un equipo */
    team?: string;
  }): Promise<QueuePage> {
    const q = new URLSearchParams({
      kind: opts.kind,
      state: opts.state,
      page: String(opts.page ?? 1),
    });
    if (opts.team) q.set('team', opts.team);
    return this.call<QueuePage>(`/api/queue?${q}`);
  }

  /** Lo que pasa en una fecha y no es trabajo. Del departamento, como los
   *  objetivos: lo escribe el lead global y lo ve todo el mundo. */
  async calendarEvents(): Promise<CalendarEvent[]> {
    const out = await this.call<{ items: CalendarEvent[] }>(
      '/api/collections/calendar_events/records?perPage=500&sort=start',
    );
    return out.items;
  }

  async prefs(strict = false): Promise<Prefs> {
    if (!this.me) return {};
    try {
      const out = await this.call<{ items: { id: string; value?: Prefs }[] }>(
        '/api/collections/prefs/records?perPage=1',
      );
      const row = out.items[0];
      return row?.value ?? {};
    } catch (e) {
      if (strict) throw e;
      // Sin preferencias se ve lo de siempre. Una lista que falla no es motivo
      // para no dejar entrar a nadie.
      return {};
    }
  }

  /** Parche personal. Se relee antes de escribir y se serializan los cambios
   *  de esta app: elegir Módulos no debe borrar los pins (ni al revés). Un fallo
   *  al leer aborta el guardado; nunca sustituye las preferencias por {}. */
  async setPrefs(patch: Prefs): Promise<void> {
    const user = this.me?.id;
    if (!user) return;
    const write = this.prefWrite.catch(() => {}).then(async () => {
      if (this.me?.id !== user) return;
      const out = await this.call<{ items: { id: string; value?: Prefs }[] }>(
        '/api/collections/prefs/records?perPage=1',
      );
      if (this.me?.id !== user) return;
      const row = out.items[0];
      const value = { ...row?.value, ...patch };
      if (row) await this.update('prefs', row.id, { value });
      else {
        await this.create('prefs', { user, value });
      }
    });
    this.prefWrite = write;
    await write;
  }

  threadRecord(id: string) {
    return this.call<ThreadRecord>(`/api/collections/threads/records/${encodeURIComponent(id)}`);
  }

  // ---- AGENTS.md del departamento ----

  /** La versión vigente de un rol: la más reciente. `null` si todavía no hay. */
  async prompts() {
    return this.call<PromptInfo[]>('/api/prompts');
  }
  async prompt(key: string) {
    return this.call<PromptInfo>(`/api/prompt?key=${encodeURIComponent(key)}`);
  }
  /** Guardar es una versión nueva; `reset` vuelve al original del binario. */
  savePrompt(key: string, content: string, reset = false) {
    return this.call<PromptInfo>('/api/prompt', {
      method: 'POST',
      body: JSON.stringify({ key, content, reset }),
    });
  }

  // ---- tokens de agente ----

  /** Los míos; el lead global recibe los de todos (lo decide la regla). */
  async tokens(): Promise<(AgentToken & { ownerName: string })[]> {
    const out = await this.call<{
      items: (AgentToken & { expand?: { owner?: { display_name?: string; email?: string; deleted_at?: string } } })[];
    }>('/api/collections/agent_tokens/records?perPage=500&sort=-created&expand=owner');
    return out.items.map((t) => ({ ...t, ownerName: named(t.expand?.owner, '') }));
  }

  createToken(name: string, days: number) {
    return this.call<AgentToken>('/api/tokens', { method: 'POST', body: JSON.stringify({ name, days }) });
  }

  /** `days` desde hoy o desde la caducidad actual, la más tarde; 0 la quita. */
  extendToken(id: string, days: number) {
    return this.call<AgentToken>(`/api/tokens/${id}/extend`, { method: 'POST', body: JSON.stringify({ days }) });
  }

  renameToken(id: string, name: string) {
    return this.call<AgentToken>(`/api/tokens/${id}/rename`, { method: 'POST', body: JSON.stringify({ name }) });
  }

  revokeToken(id: string) {
    return this.call<AgentToken>(`/api/tokens/${id}/revoke`, { method: 'POST', body: '{}' });
  }

  /** Contra qué se compara lo que leyó cada agente. */
  agentReleases() {
    return this.call<AgentReleases>('/api/agents/release');
  }

  // ---- IA de la instancia y Grill Me ----

  /** Si hay IA y con qué modelo. URL y pista de la clave, sólo al lead global. */
  aiConfig() {
    return this.call<AiConfig>('/api/ai/config');
  }
  /** Sólo el lead global. Una clave vacía conserva la guardada. */
  saveAiConfig(body: { base_url?: string; api_key?: string; model?: string; clear?: boolean }) {
    return this.call<AiConfig>('/api/ai/config', { method: 'POST', body: JSON.stringify(body) });
  }
  /** Lista los modelos del proxy: con lo escrito, o con lo guardado. */
  testAi(body: { base_url?: string; api_key?: string } = {}) {
    return this.call<{ models: string[]; ms: number }>('/api/ai/test', { method: 'POST', body: JSON.stringify(body) });
  }
  grillSessions(team = '') {
    return this.call<{ sessions: GrillSession[]; configured: boolean }>(
      `/api/grillme/sessions${team ? `?team=${encodeURIComponent(team)}` : ''}`);
  }
  /** Una sesión nace con su primer mensaje y su modo; el turno corre en el servidor. */
  grillCreate(team: string, mode: GrillMode, msg: GrillOutgoing) {
    return this.call<GrillSession>('/api/grillme/sessions', { method: 'POST', body: JSON.stringify({ team, mode, ...msg }) });
  }
  grillGet(id: string) {
    return this.call<GrillDetail>(`/api/grillme/sessions/${id}`);
  }
  grillSend(id: string, msg: GrillOutgoing) {
    return this.call<GrillSession>(`/api/grillme/sessions/${id}/messages`, { method: 'POST', body: JSON.stringify(msg) });
  }
  /** Sube una imagen o un audio suelto; se liga a la sesión al mandarse. */
  grillUpload(file: File, transcript = '') {
    const form = new FormData();
    form.append('file', file, file.name);
    if (transcript) form.append('transcript', transcript);
    return this.call<GrillFile>('/api/grillme/files', { method: 'POST', body: form });
  }
  /** La transcripción que hizo el navegador. */
  grillTranscript(id: string, transcript: string) {
    return this.call<GrillFile>(`/api/grillme/files/${id}`, { method: 'PATCH', body: JSON.stringify({ transcript }) });
  }
  async grillDropFile(id: string) {
    await this.call<unknown>(`/api/grillme/files/${id}`, { method: 'DELETE' });
  }
  /** El menú de @: los proyectos (o lo que hay dentro de `kind`/`id`), o lo que se llama como `q`. */
  grillRefs(p: { team?: string; kind?: string; id?: string; q?: string }) {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(p)) if (v) qs.set(k, v);
    return this.call<GrillRef[]>(`/api/grillme/refs?${qs}`);
  }
  grillRename(id: string, title: string) {
    return this.call<GrillSession>(`/api/grillme/sessions/${id}`, { method: 'PATCH', body: JSON.stringify({ title }) });
  }
  async grillDelete(id: string) {
    await this.call<unknown>(`/api/grillme/sessions/${id}`, { method: 'DELETE' });
  }
  /** Lo que la persona corrigió a mano en el resumen de la propuesta. */
  /** Corrige a mano el README de un proyecto nuevo de la propuesta. */
  grillReadmeEdit(id: string, key: string, markdown: string) {
    return this.call<{ readme: string; readme_html: string }>(`/api/grillme/sessions/${id}/projects/${encodeURIComponent(key)}/readme`, {
      method: 'PUT', body: JSON.stringify({ markdown }),
    });
  }
  /** Corrige a mano una página de la wiki propuesta, antes de escribirla. */
  grillDocEdit(id: string, key: string, markdown: string) {
    return this.call<{ markdown: string; html: string }>(`/api/grillme/sessions/${id}/docs/${encodeURIComponent(key)}`, {
      method: 'PUT', body: JSON.stringify({ markdown }),
    });
  }
  grillSummaryEdit(id: string, markdown: string) {
    return this.call<{ summary: string; summary_html: string }>(`/api/grillme/sessions/${id}/summary`, {
      method: 'PUT', body: JSON.stringify({ markdown }),
    });
  }
  /** Lo que la persona corrigió a mano en el spec. */
  grillSpecEdit(id: string, markdown: string) {
    return this.call<GrillSpec>(`/api/grillme/sessions/${id}/spec`, { method: 'PUT', body: JSON.stringify({ markdown }) });
  }
  /** Crear la estructura de la propuesta, como quien la pulsa. */
  grillBubble(id: string) {
    return this.call<GrillBubbled>(`/api/grillme/sessions/${id}/bubble`, { method: 'POST', body: '{}' });
  }

  // ---- furia de IA ----

  furyRules() {
    return this.call<{ on: boolean; rules: FuryRules; defaults: FuryRules; levels: FuryLevel[] }>('/api/fury/rules');
  }

  /** Sólo el lead global. `reset` vuelve a las de serie. */
  saveFuryRules(rules: FuryRules | null, reset = false) {
    return this.call<{ on: boolean; rules: FuryRules }>('/api/fury/rules', {
      method: 'POST',
      body: JSON.stringify(reset ? { reset: true } : { rules }),
    });
  }

  /** Mi furia: lo asignado a mí y las burbujas de las que respondo. */
  myFury() {
    return this.call<{ on: boolean; level: FuryLevel; items: FuryPreview['items'] }>('/api/fury/me');
  }

  /** El webhook de los semáforos (lead global). `secret` sólo llega al
   *  configurarlo la primera vez o al rotarlo. */
  furyHook() {
    return this.call<FuryHook>('/api/fury/hook');
  }
  saveFuryHook(body: { url?: string; rotate?: boolean }) {
    return this.call<FuryHook & { secret?: string }>('/api/fury/hook', { method: 'POST', body: JSON.stringify(body) });
  }
  testFuryHook() {
    return this.call<FuryHook & { sent: number; failed: number; status: string }>('/api/fury/hook/test', { method: 'POST', body: '{}' });
  }

  /** Los webhooks de las integraciones (sólo el lead global) y los eventos que hay. */
  webhooks() {
    return this.call<{ webhooks: Webhook[]; events: string[] }>('/api/webhooks');
  }
  /** Crear uno: el secreto sale en la respuesta, y es la única vez. */
  createWebhook(body: WebhookEdit) {
    return this.call<Webhook & { secret: string }>('/api/webhooks', { method: 'POST', body: JSON.stringify(body) });
  }
  saveWebhook(id: string, body: WebhookEdit & { rotate?: boolean }) {
    return this.call<Webhook & { secret?: string }>(`/api/webhooks/${id}`, { method: 'POST', body: JSON.stringify(body) });
  }
  testWebhook(id: string) {
    return this.call<Webhook & { ok: boolean }>(`/api/webhooks/${id}/test`, { method: 'POST', body: '{}' });
  }
  async deleteWebhook(id: string) {
    await this.call<unknown>(`/api/webhooks/${id}`, { method: 'DELETE' });
  }

  /** Qué dispararía ahora con estas reglas, aunque la función esté apagada. */
  furyPreview(rules: FuryRules) {
    return this.call<FuryPreview>('/api/fury/preview', { method: 'POST', body: JSON.stringify({ rules }) });
  }

  // ---- gestión de personas (lead global) ----

  // ---- prioridad de un hilo y secuencia (lead global) ----

  /** La prioridad PROPIA de un hilo; vacía la quita. */
  setThreadPriority(id: string, priority: string) {
    return this.update<ThreadRecord>('threads', id, { priority });
  }

  /** El paso de un hilo en la secuencia; 0 lo saca de ella. */
  setSequence(id: string, sequence: number) {
    return this.update<ThreadRecord>('threads', id, { sequence });
  }

  /** Terminar un hilo: pasa al estado «completado» de su proyecto. */
  completeThread(id: string) {
    return this.call<{ id: string; state: string }>(`/api/threads/${id}/complete`, { method: 'POST' });
  }

  /** Todas, borradas incluidas: restaurar necesita verlas. */
  async allPeople(): Promise<PersonAdmin[]> {
    const out = await this.call<{ items: PersonAdmin[] }>(
      '/api/collections/users/records?perPage=500&sort=display_name,email',
    );
    return out.items;
  }

  /** Cuántos proyectos tiene cada persona, `user` → nombres. */
  async membershipsByPerson(): Promise<Record<string, string[]>> {
    const out = await this.call<{
      items: { user: string; expand?: { workspace?: { name?: string } } }[];
    }>('/api/collections/memberships/records?perPage=1000&expand=workspace');
    const by: Record<string, string[]> = {};
    for (const m of out.items) (by[m.user] ??= []).push(m.expand?.workspace?.name ?? '?');
    return by;
  }

  createPerson(fields: { email: string; name: string; password: string; role: 'lead' | 'member' }) {
    return this.call<PersonAdmin>('/api/people', { method: 'POST', body: JSON.stringify(fields) });
  }

  /** El rol GLOBAL de una persona. No confundir con `setRole`, que es el de su
   *  membresía en un proyecto. */
  setGlobalRole(id: string, role: 'lead' | 'member') {
    return this.update<PersonAdmin>('users', id, { role });
  }

  deletePerson(id: string) {
    return this.call<PersonAdmin>(`/api/people/${id}/delete`, { method: 'POST', body: '{}' });
  }

  restorePerson(id: string) {
    return this.call<PersonAdmin>(`/api/people/${id}/restore`, { method: 'POST', body: '{}' });
  }

  /** Cambiar lo mío: nombre, o el avatar (con `FormData`). Deja `me` al día,
   *  que es lo que lee el resto de la aplicación. */
  async updateMe(fields: Record<string, unknown> | FormData): Promise<Person> {
    if (!this.me) throw new Error('sin sesión');
    const out = await this.call<Person>(`/api/collections/users/records/${this.me.id}`, {
      method: 'PATCH',
      body: fields instanceof FormData ? fields : JSON.stringify(fields),
    });
    this.me = { ...this.me, ...out };
    return this.me;
  }

  /** Cambiar la contraseña.
   *
   *  PocketBase rota el `tokenKey` de la persona al cambiarla, así que el token
   *  con el que se hizo la petición deja de valer en ese mismo instante —y con él
   *  el de cualquier agente que usara esta sesión—. Se vuelve a entrar con la
   *  nueva para que la pantalla no se quede sin sesión a media frase. */
  async changePassword(oldPassword: string, password: string) {
    if (!this.me) throw new Error('sin sesión');
    const email = this.me.email;
    await this.call(`/api/collections/users/records/${this.me.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ oldPassword, password, passwordConfirm: password }),
    });
    return this.signIn(email, password);
  }

  /** Everybody with an account. Listing people is open to anybody signed in —
   *  that is what makes an invitation possible — and it is deliberately NOT the
   *  same list as a workspace's roster. */
  async people() {
    const out = await this.call<{ items: Person[] }>(
      `/api/collections/users/records?perPage=500&sort=display_name,email` +
        // A quien se invita tiene que poder entrar.
        `&filter=${encodeURIComponent(`deleted_at = ""`)}`,
    );
    return out.items;
  }

  /** Cuánto cabe en cada campo de texto, `colección.campo` → caracteres. Lo
   *  dice el esquema del servidor; ver `lib/limits`. */
  limits(): Promise<Limits> {
    return this.call<Limits>('/api/limits');
  }

  /** Qué está corriendo. Sin sesión: es la misma respuesta que mira el
   *  healthcheck del contenedor, y una que necesitara sesión no serviría para
   *  eso. */
  async version(): Promise<Version> {
    try {
      const out = await this.call<Version>('/api/version');
      return { version: out.version ?? '', latest: out.latest ?? '', stale: !!out.stale, boot: !!out.boot };
    } catch {
      return { version: '', latest: '', stale: false, boot: false };
    }
  }

  /** Actualizar esta instancia. Contesta 202 y el servidor se va: quien cambia
   *  la versión y sabe deshacerlo es el arranque, no él. Lo que sigue es
   *  esperar a que `/api/version` diga otro número. */
  selfUpdate(version?: string) {
    return this.call<{ from: string; to: string; backup: string }>('/api/update', {
      method: 'POST',
      body: JSON.stringify(version ? { version } : {}),
    });
  }

  // ---- dónde vive el código ----------------------------------------------
  //
  // Una fila por repositorio. No es el árbol de markdown del workspace —ése lo
  // escribe este servidor y no se elige— sino el enlace a donde está el código,
  // que este servidor no toca.

  async repos(workspace: string): Promise<Repo[]> {
    const out = await this.call<{ items: Repo[] }>(
      `/api/collections/workspace_repos/records?perPage=100&sort=created` +
        `&filter=${encodeURIComponent(`workspace='${workspace}'`)}`,
    );
    return out.items;
  }

  addRepo(workspace: string, url: string, name = '') {
    return this.create<Repo>('workspace_repos', { workspace, url, name });
  }

  /** Connect a forge's webhook: a new secret, shown once. */
  connectRepoHook(id: string) {
    return this.call<{ path: string; secret: string }>(`/api/repos/${id}/hook`, { method: 'POST' });
  }
  disconnectRepoHook(id: string) {
    return this.call<unknown>(`/api/repos/${id}/hook`, { method: 'DELETE' });
  }

  removeRepo(id: string) {
    return this.remove('workspace_repos', id);
  }

  /** Mi papel AQUÍ. El lead global escribe en todas partes; los demás, sólo
   *  donde su membresía dice lead. Se pregunta con una fila y no con el roster
   *  entero porque la respuesta es una palabra. */
  async myRole(workspace: string): Promise<'lead' | 'member' | ''> {
    if (this.me?.role === 'lead') return 'lead';
    try {
      const out = await this.call<{ items: { role: 'lead' | 'member' }[] }>(
        `/api/collections/memberships/records?perPage=1&fields=role` +
          `&filter=${encodeURIComponent(
            `workspace='${workspace}' && user='${this.me?.id ?? ''}'`,
          )}`,
      );
      return out.items[0]?.role ?? '';
    } catch {
      return '';
    }
  }

  // ---- el inventario ------------------------------------------------------
  //
  // Verlo se ASIGNA, y se asigna con una fila. Preguntar "¿me toca?" es leer la
  // propia: la regla deja ver la tuya y ninguna más, así que la aplicación puede
  // averiguar si tiene permiso sin pedir permiso para averiguarlo.
  async seesInventory() {
    if (this.me?.role === 'lead') return true;
    try {
      const out = await this.call<{ totalItems: number }>(
        `/api/collections/inventory_access/records?perPage=1` +
          `&filter=${encodeURIComponent(`user='${this.me?.id ?? ''}'`)}`,
      );
      return out.totalItems > 0;
    } catch {
      return false;
    }
  }

  /** Quién puede verlo. Sólo el lead global lo lee entero: repartirlo es su
   *  trabajo. */
  async inventoryAccess() {
    const out = await this.call<{
      items: { id: string; user: string; expand?: { user?: { display_name?: string; email?: string } } }[];
    }>('/api/collections/inventory_access/records?perPage=200&expand=user');
    return out.items.map((r) => ({
      id: r.id,
      user: r.user,
      name: r.expand?.user?.display_name || r.expand?.user?.email || 'sin nombre',
    }));
  }

  grantInventory(user: string) {
    return this.create<{ id: string }>('inventory_access', { user });
  }

  async invGroups(): Promise<InvGroup[]> {
    const out = await this.call<{ items: (InvGroup & { collectionId: string })[] }>(
      '/api/collections/inventory_groups/records?perPage=200&sort=position,name',
    );
    // Las cuentas se piden aparte y en una sola llamada: una galería que cuesta
    // una petición por tarjeta es una galería que se deja de dibujar.
    const items = await this.call<{ items: { group: string }[] }>(
      '/api/collections/inventory_items/records?perPage=500&fields=group',
    );
    const by: Record<string, number> = {};
    for (const i of items.items) by[i.group] = (by[i.group] ?? 0) + 1;
    return out.items.map((g) => ({
      ...g,
      items: by[g.id] ?? 0,
      image: g.image ? this.fileUrl('inventory_groups', g.id, String(g.image)) : '',
    }));
  }

  createInvGroup(fields: { name: string; note?: string; art?: string }) {
    return this.create<{ id: string }>('inventory_groups', fields);
  }

  createInvItem(fields: Record<string, unknown>) {
    return this.create<{ id: string }>('inventory_items', fields);
  }

  async invItems(group: string): Promise<InvItem[]> {
    const out = await this.call<{ items: (InvItem & { collectionId: string })[] }>(
      `/api/collections/inventory_items/records?perPage=500&sort=position,name` +
        `&filter=${encodeURIComponent(`group='${group}'`)}`,
    );
    return out.items.map((i) => ({
      ...i,
      image: i.image ? this.fileUrl('inventory_items', i.id, String(i.image)) : '',
    }));
  }

  /** La url de un archivo de PocketBase. Las imágenes del inventario no van a
   *  `assets/` del workspace a propósito: ese árbol es de un proyecto, y una
   *  factura de dominio no pertenece a ninguno. */
  fileUrl(collection: string, id: string, file: string) {
    return `/api/files/${collection}/${id}/${file}`;
  }

  /** Lo dicho en un thread, del más viejo al más nuevo: una conversación se lee
   *  hacia abajo, y la última línea es la que estabas esperando. */
  async comments(thread: string): Promise<Comment[]> {
    const out = await this.call<{
      items: {
        id: string; thread: string; author: string; body: string; created: string;
        expand?: { author?: { display_name?: string; email?: string; deleted_at?: string; avatar?: string } };
      }[];
    }>(
      `/api/collections/comments/records?perPage=500&sort=created&expand=author` +
        `&filter=${encodeURIComponent(`thread='${thread}'`)}`,
    );
    return out.items.map((c) => ({
      id: c.id,
      thread: c.thread,
      author: c.author,
      name: named(c.expand?.author, 'alguien'),
      avatar: avatarUrl({ id: c.author, avatar: c.expand?.author?.avatar }, '64x64'),
      body: c.body,
      created: c.created,
      mine: c.author === this.me?.id,
    }));
  }

  /** El autor NO se manda: lo estampa el servidor, y por eso nadie firma como
   *  otro. Mandarlo desde aquí sería pedir permiso para algo ya decidido. */
  comment(thread: string, body: string) {
    return this.create<{ id: string }>('comments', { thread, body });
  }

  /** "Sigo aquí." The server stamps the time; this only says who asked. */
  beat() {
    return this.call<{ at: string }>('/api/presence', { method: 'POST' });
  }

  /** Claim a realtime stream as this person, and say what to hear about.
   *
   *  The EventSource that opened the stream is ANONYMOUS — it cannot carry a
   *  header — so this is where the token arrives and where the connection stops
   *  being a stranger's. Sending it again with a different list replaces the
   *  subscriptions rather than adding to them, which is PocketBase's contract
   *  and not ours. */
  subscribe(clientId: string, subscriptions: string[]) {
    return this.call<unknown>('/api/realtime', {
      method: 'POST',
      body: JSON.stringify({ clientId, subscriptions }),
    });
  }

  /** Who has said it lately. One row per person, so this is small by
   *  construction; WHAT counts as online is decided by the reader, not stored. */
  async presence() {
    const out = await this.call<{
      items: { user: string; at: string; expand?: { user?: { display_name?: string; email?: string; deleted_at?: string; avatar?: string } } }[];
    }>('/api/collections/presence/records?perPage=200&expand=user');
    return out.items.filter((r) => !r.expand?.user?.deleted_at).map((r) => ({
      id: r.user,
      at: r.at,
      avatar: avatarUrl({ id: r.user, avatar: r.expand?.user?.avatar }, '64x64'),
      name: r.expand?.user?.display_name || r.expand?.user?.email || 'alguien',
    }));
  }

  /** An invitation is a ROW: one person, one workspace, one role. The server
   *  decides who may write it — this workspace's lead, or the global one. */
  invite(workspace: string, user: string, role: 'lead' | 'member' = 'member') {
    return this.create<{ id: string }>('memberships', { workspace, user, role });
  }

  setRole(membership: string, role: 'lead' | 'member') {
    return this.update('memberships', membership, { role });
  }

  bubbles(workspace: string) {
    return this.list<{ id: string; name: string; closed_at?: string }>('bubbles', workspace, 'name');
  }

  /** The derived priorities, by BUBBLE. A VIEW collection: the server computes
   *  it from impact × urgency, and nothing writes to it. */
  priorities(workspace: string) {
    return this.list<{ id: string; priority: string }>('bubble_priority', workspace, 'id');
  }

  /** The department's inbox: captured before anybody knows whose it is. */
  async inbox() {
    const out = await this.call<{ items: InboxItem[] }>(
      '/api/collections/inbox_items/records?perPage=500&sort=-created',
    );
    return out.items;
  }

  private async list<T>(collection: string, workspace: string, sort: string) {
    const out = await this.call<{ items: T[] }>(
      `/api/collections/${collection}/records?perPage=500&sort=${sort}` +
        `&filter=${encodeURIComponent(`workspace='${workspace}'`)}`,
    );
    return out.items;
  }

  create<T>(collection: string, fields: Record<string, unknown>) {
    return this.call<T>(`/api/collections/${collection}/records`, {
      method: 'POST',
      body: JSON.stringify(fields),
    });
  }

  update<T>(collection: string, id: string, fields: Record<string, unknown>) {
    return this.call<T>(`/api/collections/${collection}/records/${id}`, {
      method: 'PATCH',
      body: JSON.stringify(fields),
    });
  }

  remove(collection: string, id: string) {
    return this.call<unknown>(`/api/collections/${collection}/records/${id}`, { method: 'DELETE' });
  }

  board(workspace: string) {
    return this.call<Board>(`/api/workspaces/${workspace}/board`);
  }

  /** TODOS: las burbujas de cada workspace que alcanzas, en un solo board.
   *
   *  Lo agrega el servidor y no este cliente. Pedir un board por workspace
   *  serían N respuestas calculadas en N instantes distintos —el calor es
   *  función del tiempo— y comparar dos burbujas medidas contra dos «ahora» es
   *  exactamente lo que esta pantalla existe para no hacer.
   *
   *  `shared` es «Todos los equipos» (sólo lead global): el servidor deja fuera
   *  todo proyecto de un equipo personal, también el tuyo. */
  allBoard(scope: '' | 'shared' = '') {
    return this.call<Board>(scope ? `/api/board?scope=${scope}` : '/api/board');
  }

  /** Qué se movió, por archivo. Lo calcula git, que ya tiene la respuesta:
   *  cada escritura aquí es un commit. `since` vacío es EL CICLO — la misma
   *  ventana contra la que se mide todo lo demás. */
  async changes(workspace: string, since = '') {
    const out = await this.call<{ changes: Churn[] }>(
      `/api/workspaces/${workspace}/changes${since ? `?since=${encodeURIComponent(since)}` : ''}`,
    );
    return out.changes;
  }

  /** Y lo mismo en palabras: el parche que git escribe, MÁS los dos lados. Un
   *  parche es lo que git imprime; dos documentos es lo que una vista de diff
   *  necesita, y reconstruir un lado a partir del otro en el navegador sería una
   *  segunda implementación de «qué cambió». */
  diff(workspace: string, path: string, since = '') {
    return this.call<{ path: string; diff: string; before: string; after: string }>(
      `/api/workspaces/${workspace}/diff?path=${encodeURIComponent(path)}` +
        (since ? `&since=${encodeURIComponent(since)}` : ''),
    );
  }

  tree(workspace: string) {
    return this.call<{ entries: Entry[] }>(`/api/workspaces/${workspace}/tree`);
  }

  search(workspace: string, q: string) {
    return this.call<{ hits: any[] }>(
      `/api/workspaces/${workspace}/search?q=${encodeURIComponent(q)}`,
    );
  }

  /** Mine by default; the global lead can read the department inbox's TTLs. */
  readPlanner() {
    return this.call<{ board: Board; inbox: InboxItem[]; artifacts: Artifact[] }>('/api/planner/read');
  }

  personalNotes() { return this.call<{items:PersonalNote[]}>('/api/collections/personal_notes/records?perPage=500&sort=-updated'); }
  personalAssets() { return this.call<{items:PersonalAsset[]}>('/api/collections/personal_assets/records?perPage=500&sort=-created'); }
  fileToken() { return this.call<{token:string}>('/api/files/token',{method:'POST'}); }
  uploadPersonal(file:File,workspace='',note='') {
    const form=new FormData();form.set('owner',this.me?.id??'');form.set('workspace',workspace);form.set('note',note);form.set('name',file.name.slice(0,200));form.set('file',file);
    return this.call<PersonalAsset>('/api/collections/personal_assets/records',{method:'POST',body:form});
  }
  personalFile(a:PersonalAsset,token:string,download=false) {return `/api/files/${a.collectionId}/${a.id}/${encodeURIComponent(a.file)}?token=${encodeURIComponent(token)}${download?'&download=1':''}`;}

  async artifacts(scope?: 'inbox') {
    return this.call<{ agent: AgentStatus; artifacts: Artifact[] }>(
      '/api/artifacts' + (scope ? '?scope=inbox' : ''),
    );
  }

  async artifact(id: string) {
    return this.call<Artifact>(`/api/artifacts/${id}`);
  }

  deleteArtifact(id: string) {
    return this.call(`/api/artifacts/${id}`, { method: 'DELETE' });
  }

  async answerArtifact(
    id: string,
    answers: { question: string; verdict: 'accepted' | 'override'; text?: string }[],
  ) {
    return this.call<Artifact>(`/api/artifacts/${id}/answers`, {
      method: 'POST',
      body: JSON.stringify({ answers }),
    });
  }

  async pinArtifact(id: string, pinned: boolean) {
    return this.call<Artifact>(`/api/artifacts/${id}/pin`, {
      method: 'POST',
      body: JSON.stringify({ pinned }),
    });
  }

  /** Markdown → HTML by the server's renderer. The browser has none, and a
   *  second one is how two screens show the same document differently. */
  async renderMarkdown(content: string, workspace = '') {
    const out = await this.call<{ html: string }>('/api/markdown', {
      method: 'POST',
      body: JSON.stringify({ content, workspace }),
    });
    return out.html;
  }

  /** Una imagen para una nota del inbox.
   *
   *  No va a ningún `assets/`: una nota no tiene workspace, que es justo lo que
   *  la hace una nota. Se guarda como archivo del propio registro —como las
   *  imágenes del inventario— y la nota la cita por su URL completa, que en un
   *  registro de la base no tiene el problema que tendría en un documento de
   *  git: aquí nadie la va a leer desde un clon.
   *
   *  `files+` AÑADE al campo en vez de reemplazarlo; sin el `+` cada pegado
   *  borraría la imagen anterior, y la nota citaría archivos que ya no
   *  existen. */
  async attachToNote(note: string, file: File): Promise<{ path: string }> {
    const form = new FormData();
    form.append('files+', file);
    const rec = await this.call<{ files?: string[] }>(
      `/api/collections/inbox_items/records/${note}`,
      { method: 'PATCH', body: form },
    );
    const names = rec.files ?? [];
    const name = names[names.length - 1];
    if (!name) throw new Error('la imagen no se guardó');
    return { path: this.fileUrl('inbox_items', note, name) };
  }

  /** Attach an image. It lands in `assets/`, is committed like every other
   *  write, and comes back as the path a document refers to it by — the SHORT
   *  one, because that is what the layout says and what survives a move. */
  async uploadAsset(workspace: string, file: File, name = '') {
    const form = new FormData();
    form.append('file', file);
    if (name) form.append('name', name);
    return this.call<{ path: string; url: string; bytes: number; image: boolean }>(
      `/api/workspaces/${workspace}/asset`,
      { method: 'POST', body: form },
    );
  }

  readThread(thread: string) {
    return this.call<Doc>(`/api/threads/${thread}/document`);
  }

  readPath(workspace: string, path: string) {
    return this.call<Doc>(
      `/api/workspaces/${workspace}/document?path=${encodeURIComponent(path)}`,
    );
  }

  // Every write goes through here, and every write carries the hash it read.
  // That is the only thing standing between two editors and a lost paragraph.
  patchThread(thread: string, patch: Record<string, unknown>) {
    return this.call<Doc>(`/api/threads/${thread}/document`, {
      method: 'PATCH',
      body: JSON.stringify(patch),
    });
  }

  /** Remove a page. Only under `docs/` — a thread's document belongs to the
   *  thread, and the server refuses it by that door for the same reason. */
  removePath(workspace: string, path: string) {
    return this.call<unknown>(
      `/api/workspaces/${workspace}/document?path=${encodeURIComponent(path)}`,
      { method: 'DELETE' },
    );
  }

  /** Renombra un archivo: una página de la wiki (en docs/) o una de un hilo
   *  (en su carpeta). Devuelve la ruta nueva. No pisa a otro. */
  renamePath(workspace: string, from: string, to: string) {
    return this.call<{ from: string; path: string }>(`/api/workspaces/${workspace}/document/move`, {
      method: 'POST',
      body: JSON.stringify({ from, to }),
    });
  }

  patchPath(workspace: string, path: string, patch: Record<string, unknown>) {
    return this.call<Doc>(`/api/workspaces/${workspace}/document`, {
      method: 'PATCH',
      body: JSON.stringify({ path, ...patch }),
    });
  }
}

/** La IA de la instancia (Ajustes → IA). La clave nunca viaja: `key_hint`. */
export type AiConfig = { configured: boolean; model: string; base_url?: string; key_hint?: string; updated?: string };

export type GrillMode = 'chat' | 'plan' | 'spec';
export type GrillSession = {
  id: string; title: string; team: string; mode: GrillMode; status: 'idle' | 'thinking' | 'failed';
  error: string; boxes: number; spec: boolean; created: string; updated: string;
};
/** Una imagen o un audio de una sesión (el audio, con la transcripción del navegador). */
export type GrillFile = { id: string; kind: 'image' | 'audio'; name: string; file: string; transcript?: string };
/** Algo citado con @: un proyecto, un módulo, un hilo o un archivo (de un proyecto: `id` + `path`). */
export type GrillRef = {
  kind: 'project' | 'bubble' | 'thread' | 'file'; id: string; path?: string; label: string;
  sub?: string; more?: boolean; done?: boolean;
};
/** Un comentario sobre lo propuesto: el texto marcado y la nota. */
export type GrillComment = { on: 'spec' | 'summary' | 'map' | `readme:${string}` | `doc:${string}`; quote: string; note: string };
export type GrillOutgoing = { text: string; files?: string[]; refs?: GrillRef[]; comments?: GrillComment[] };
export type GrillSpec = {
  title: string; html: string; markdown: string; manual: boolean; summary_html: string; applied: boolean; edits: number;
  where?: string; url?: string; thread?: string; before?: string; after?: string;
};
export type GrillToolCall = { id: string; type: string; function: { name: string; arguments: string } };
export type GrillMessage = {
  id: string; role: 'user' | 'assistant' | 'tool'; content: string; html?: string; created: string;
  data?: { tool_calls?: GrillToolCall[]; tool_call_id?: string; name?: string; failed?: boolean;
    files?: GrillFile[]; refs?: GrillRef[];
    /** El cuerpo de cada pregunta de ask_user, ya en HTML: puede traer diagramas. */
    q_html?: Record<string, string>; comments?: GrillComment[] };
};
export type GrillLevel = 'high' | 'mid' | 'low' | '';
export type GrillItem = {
  key: string; title: string; why?: string; next?: string; thread?: string;
  steps?: string[]; priority?: string; step?: number;
};
export type GrillBox = {
  key: string; title: string; why?: string; project: { id?: string; key?: string; name?: string };
  bubble?: string; outcome?: string; impact?: GrillLevel; urgency?: GrillLevel; items: GrillItem[];
};
/** Un proyecto que la propuesta crea, con su README. */
export type GrillNewProject = { key: string; name: string; why?: string; readme?: string; edited?: boolean };
/** Una página de la wiki que la propuesta escribe: la especificación del proyecto. */
export type GrillWikiDoc = { key: string; title: string; project: { id?: string; key?: string }; path: string; markdown: string; edited?: boolean };
export type GrillBoard = { summary?: string; projects?: GrillNewProject[]; docs?: GrillWikiDoc[]; boxes: GrillBox[]; edited?: boolean };
export type GrillLog = {
  key: string; kind: 'project' | 'readme' | 'doc' | 'bubble' | 'thread' | 'sequence' | 'priority';
  did: 'created' | 'linked' | 'set' | 'written' | 'skipped' | 'failed'; name?: string; id?: string; url?: string; note?: string;
};
export type GrillBubbled = {
  projects?: Record<string, string>; bubbles?: Record<string, string>; threads?: Record<string, string>; log?: GrillLog[];
  /** los proyectos nuevos ya creados, por key; y sus README ya escritos */
  new_projects?: Record<string, string>; readmes?: Record<string, boolean>;
  /** las páginas de la wiki ya escritas, por key */
  docs?: Record<string, { workspace: string; path: string }>;
};
export type GrillDetail = {
  session: GrillSession; messages: GrillMessage[]; board: GrillBoard; bubbled: GrillBubbled; spec: GrillSpec | null;
  summary_html: string; readme_html?: Record<string, string>; project_links?: Record<string, string>;
  doc_html?: Record<string, string>; doc_links?: Record<string, string>;
  names: Record<string, string>; links: Record<string, string>; sequence: boolean; lead: boolean; running: boolean;
};

export const api = new Api();
