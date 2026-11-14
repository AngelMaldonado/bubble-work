<script lang="ts">
  import Loading from './components/Loading.svelte';
  import Icon from './components/Icon.svelte';
  import { effectiveFeatures, teamsWith } from './lib/features';
  import { api, type Board as BoardData, type Features, type Person, type Prefs, type ThreadHeat, type ThreadTemplate, type Version, type Workspace } from './lib/api';
  import { i18n } from './lib/i18n';
  import { isEditable } from './lib/keys';
  import { promptsUrl, allUrl, artifactUrl, boardUrl, inventoryUrl, parse, plannerUrl, readonlyInboxUrl, roadmapUrl, flowUrl, sequenceUrl, settingsUrl, spaceUrl, threadUrl, wikiUrl } from './lib/routes';
  import SignIn from './components/SignIn.svelte';
  import Confirm, { type Doom } from './components/Confirm.svelte';
  import Board from './components/Board.svelte';
  import Thread from './components/Thread.svelte';
  import Wiki from './components/Wiki.svelte';
  import Planner from './components/Planner.svelte';
  import ReadPlanner from './components/ReadPlanner.svelte';
  import Roadmap from './components/Roadmap.svelte';
  import Flow from './components/Flow.svelte';
  import { rememberAttentionReturn, takeAttentionReturn } from './lib/attentionReturn';
  import { workspaceBuoyancy } from './lib/workspaceBuoyancy';
  import Inventory from './components/Inventory.svelte';
  import PromptsView from './components/PromptsView.svelte';
  import Repos from './components/Repos.svelte';
  import ArtifactOrb from './components/ArtifactOrb.svelte';
  import FuryOrb from './components/FuryOrb.svelte';
  import { lastOpenBubble } from './lib/filters.svelte';
  import ThreadPins from './components/ThreadPins.svelte';
  import ArtifactView from './components/ArtifactView.svelte';
  import PersonalSpace from './components/PersonalSpace.svelte';
  import { projectColors } from './lib/projectColors.svelte';
  import { weekStart } from './lib/weekStart.svelte';
  import Omnibar, { type Command, type Hit } from './components/Omnibar.svelte';
  import { bandFace } from './lib/bands';
  import { theme } from './lib/theme.svelte';
  import NewWorkspace from './components/NewWorkspace.svelte';
  import Onboarding from './components/Onboarding.svelte';
  import { onboarding } from './lib/onboarding.svelte';
  import { teams, ALL_TEAMS } from './lib/teams.svelte';
  import People from './components/People.svelte';
  import Presence from './components/Presence.svelte';
  import { presence } from './lib/presence.svelte';
  import { Dialog, Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import Shell from './components/Shell.svelte';
  import Settings from './components/Settings.svelte';
  import SequenceView from './components/SequenceView.svelte';
  import WorkspaceSwitcher from './components/WorkspaceSwitcher.svelte';
  import ThemeToggle from './components/ThemeToggle.svelte';
  import { limited } from './lib/limits.svelte';

  // The address IS the screen. `lib/routes.ts` says what each one looks like;
  // here it is only read, and every navigation goes through `go`.
  let path = $state(location.pathname);
  addEventListener('popstate', () => (path = location.pathname));
  function go(to: string, replace = false) {
    if (to === location.pathname) return;
    history[replace ? 'replaceState' : 'pushState']({}, '', to);
    path = to;
  }
  const route = $derived(parse(path));

  let ready = $state(false);
  let signedIn = $state(false);
  // WHO is signed in, as state. `api.me` is a plain property on the client, so
  // a `$derived` that reads it has no reactive dependency at all: it is computed
  // once — while the session is still being refreshed and `api.me` is null — and
  // never again. That is how "eres lead" stayed false after the answer arrived,
  // and why a screen gated on it looked like a button that did nothing.
  let me = $state<Person | null>(null);
  // Ver el inventario se ASIGNA, así que la fila del sidebar sólo existe para
  // quien lo tiene: un lugar al que no puedes entrar, listado, es una puerta
  // cerrada con tu nombre encima.
  let seesInv = $state(false);
  // Qué partes del producto tiene encendidas el departamento. Apagada, la
  // secuencia no aparece en ningún sitio: ni columna, ni planeador, ni cajón.
  // Las del departamento, como las guarda el servidor (Ajustes → Funciones las
  // edita). Lo que se ve es `features`: matizadas por el equipo que se mira, o
  // por los de «Todos los equipos» (lib/features.ts).
  let globalFeatures = $state<Features>({ id: '', sequence: false });
  const features = $derived(
    effectiveFeatures(globalFeatures, teams.viewing ? teams.sharedTeams : teams.team ? [teams.team] : []),
  );
  // Hasta saber qué dice el equipo no se echa a nadie de una ruta: el global
  // apagado y el equipo encendido es un caso válido.
  const featuresKnown = $derived(!!features.id && !!teams.owner);
  let workspaces = $state<Workspace[]>([]);

  // Which workspace is on screen is a question the address answers. Landing on
  // `/` with no slug picks the first one and REPLACES the entry, so the back
  // button does not walk through a redirect nobody typed.
  //
  // Todos es la excepción, y a propósito: ahí NO hay workspace en pantalla, y
  // rellenarlo con el primero haría que los verbos —crear, renombrar, la wiki—
  // escribieran en un proyecto que nadie eligió.
  const isAll = $derived(route.kind === 'all');
  const readPlanning = $derived(route.kind === 'sequence' || (route.kind === 'planner' && (me?.role !== 'lead' || !!route.inboxOnly)));
  /** las pantallas que dibuja el shell, y por eso tienen esquina */
  const onShell = $derived(route.kind === 'board' || route.kind === 'all' || route.kind === 'sequence' || route.kind === 'roadmap' || route.kind === 'flow' || route.kind === 'space');
  const current = $derived(
    isAll
      ? null
      : (('slug' in route ? workspaces.find((w) => w.slug === route.slug) : null) ??
        workspaces[0] ??
        null),
  );
  // Only a BOARD with no slug gets filled in. Asking "does this route carry a
  // slug?" caught `/planeador` too, and sent them straight back to
  // the board — the planner button looked like it did nothing, because the
  // address it set was rewritten before the screen could draw.
  $effect(() => {
    if (ready && signedIn && current && route.kind === 'board' && !route.slug) {
      go(boardUrl(current.slug), true);
    }
  });
  // `/secuencia` con la función apagada no es una pantalla: se va a Todos.
  $effect(() => {
    if (ready && route.kind === 'sequence' && featuresKnown && !features.sequence) go(allUrl, true);
  });
  // Mi espacio: encendido salvo que el departamento lo apague. Antes de leer las
  // funciones (o con un servidor sin la columna) cuenta como encendido, para que
  // la entrada no parpadee.
  const spaceOn = $derived(features.space !== false);
  $effect(() => {
    if (ready && route.kind === 'space' && features.id && !spaceOn) go(allUrl, true);
  });
  // Lo mismo con el roadmap.
  $effect(() => {
    if (ready && route.kind === 'roadmap' && featuresKnown && !features.roadmap) go(allUrl, true);
  });
  // The box that scrolls. The minimap needs it: the shell holds still and the
  // pane moves, so a spy listening to the window sees a page that never scrolls.
  let paneEl = $state<HTMLElement | null>(null);
  /** lo último que reventó al dibujar, si algo reventó */
  let crash = $state<unknown>(null);
  $effect(() => {
    if (crash) console.error('bubble: la pantalla se cayó', crash);
  });


  async function boot() {
    me = await api.refresh();
    signedIn = !!me;
    if (signedIn) {
      [workspaces] = await Promise.all([api.workspaces(), teams.load().catch(() => {})]);
      // Says "here" and starts reading everybody else's. Only once signed in:
      // presence is about people, and there is nobody yet.
      presence.start();
      api.seesInventory().then((yes) => (seesInv = yes));
      Promise.all([api.features(), api.prefs().catch(() => ({}) as Prefs)]).then(([f, p]) => {
        globalFeatures = f;
        i18n.set(f.language, p.language);
      });
      api.version().then((v) => (serverVersion = devLatest(v)));
      loadHeat();
      projectColors.load().catch(() => {});
      weekStart.load().catch(() => {});
      onboarding.check();
    }
    ready = true;
  }
  boot();

  // ---- the board, fetched HERE ---------------------------------------------
  //
  // One copy, above every screen that needs it: the board draws it, the omnibar
  // searches it, and a link straight to `/w/alpha/t/14` has to resolve `#14`
  // into a thread before the board component is even on the page. Refetched
  // rather than recomputed — heat is a pure function of evidence and TIME, and
  // the server holds both.
  let board = $state<BoardData | null>(null);
  let loadingBoard = $state(false);
  let boardGeneration = 0;
  async function loadBoard() {
    const turn = ++boardGeneration;
    const owner = api.me?.id;
    const ws = current;
    const browsing = readPlanning;
    const aggregate = isAll;
    // «Todos los equipos» lo recorta el servidor: lo personal no viaja.
    const shared = teams.viewing;
    if (!ws && !aggregate && !browsing) return;
    loadingBoard = true;
    try {
      // El de todos lo compone el SERVIDOR. Pedir el board de cada workspace
      // desde aquí serían N respuestas calculadas en N instantes, y el calor es
      // función del tiempo: dos burbujas medidas contra dos «ahora» no se
      // pueden comparar, que es lo único que esta pantalla hace.
      const got = browsing ? (await api.readPlanner()).board : aggregate ? await api.allBoard(shared ? 'shared' : '') : await api.board(ws!.id);
      if (turn !== boardGeneration || owner !== api.me?.id || browsing !== readPlanning || aggregate !== isAll || shared !== teams.viewing || ws?.id !== current?.id) return;
      board = got;
      loadHeat();
      error = '';
    } catch (e) {
      if (turn === boardGeneration) error = (e as Error).message;
    } finally {
      if (turn === boardGeneration) loadingBoard = false;
    }
  }
  $effect(() => {
    me?.id;
    current?.id;
    isAll;
    readPlanning;
    teams.viewing;
    board = null;
    loadBoard();
  });

  // Qué arde en cada proyecto, para la columna de la izquierda.
  //
  // Sale del board de TODOS, que lo compone el servidor en un solo instante:
  // pedir el de cada workspace serían N respuestas calculadas en N «ahoras», y
  // el calor es función del tiempo. Dos proyectos medidos contra dos relojes no
  // se pueden ordenar entre sí, que es justo lo que esto hace.
  //
  // Se pide aparte del board de la pantalla porque la columna está siempre, se
  // esté mirando lo que se esté mirando.
  let burning = $state<Record<string, number>>({});
  let projectBuoyancy = $state<ReturnType<typeof workspaceBuoyancy>>({});
  async function loadHeat() {
    try {
      const all = readPlanning ? (await api.readPlanner()).board : await api.allBoard();
      const by: Record<string, number> = {};
      for (const b of all.bubbles) {
        if (b.heat.lifecycle === 'hot') by[b.workspace] = (by[b.workspace] ?? 0) + 1;
      }
      burning = by;
      projectBuoyancy = workspaceBuoyancy(all);
    } catch {
      // Sin esto la columna sigue funcionando: ordena por nombre y no pinta
      // nada. Una lista que desaparece porque un cálculo falló es peor que una
      // lista sin adornos.
    }
  }

  /** Los proyectos, ordenados por lo que arde.
   *
   *  Es la misma idea que el board: lo que produce flota. Un proyecto con tres
   *  burbujas calientes está por encima de uno con una, y los que no tienen
   *  ninguna se ordenan por nombre — alfabético es el orden que no se mueve
   *  solo, y una columna que se reordena sin motivo es una en la que se pulsa
   *  la fila equivocada. */
  const sortedAll = $derived(
    [...workspaces].sort((a, b) => {
      const d = (burning[b.id] ?? 0) - (burning[a.id] ?? 0);
      return d !== 0 ? d : a.name.localeCompare(b.name);
    }),
  );
  /** Los proyectos del equipo en el que se trabaja, más los de otro equipo a
   *  los que te invitaron (ésos van siempre, aparte). */
  const sorted = $derived(sortedAll.filter((w) => teams.inScope(w)));
  /** El tablero de TODOS, del equipo elegido: lo de otro contexto no se mezcla. */
  const scopedBoard = $derived.by(() => {
    if (!board || !isAll || teams.list.length < 2) return board;
    const ids = new Set(sorted.map((w) => w.id));
    return {
      ...board,
      workspaces: board.workspaces?.filter((w) => ids.has(w.id)),
      bubbles: board.bubbles.filter((b) => ids.has(b.workspace)),
      threads: board.threads.filter((t) => ids.has(t.workspace)),
    } as typeof board;
  });

  // The thread being read, resolved from the seq in the address. Null while the
  // board is still on its way — which is what makes a pasted link work.
  const open = $derived(
    route.kind === 'thread' ? (board?.threads.find((t) => t.seq === route.seq) ?? null) : null,
  );

  /** Back to the board, and ask the server what it says now: writing in a
   *  thread warms its bubble, so the board that was true when it opened is not
   *  any more. */
  // A dónde lleva «← board» cuando no es al board: al planeador, si de ahí se
  // abrió el hilo. En la sesión y consumido al usarse, igual que la tarjeta a
  // la que el planeador vuelve (`plannerReturn`).
  const backTo = {
    set(url: string) {
      try {
        sessionStorage.setItem('bw.back-to', url);
      } catch {
        // sin memoria de sesión, se vuelve al board
      }
    },
    take(): string {
      try {
        const url = sessionStorage.getItem('bw.back-to') ?? '';
        sessionStorage.removeItem('bw.back-to');
        return url;
      } catch {
        return '';
      }
    },
  };

  function attentionGo(to: string) {
    rememberAttentionReturn(api.me?.id ?? 'local', path, to);
    go(to);
  }

  // Lo tuyo con furia: un hilo abre el hilo; una burbuja, su tablero con su
  // cajón abierto (como desde la secuencia).
  function openFury(it: { kind: string; id: string; workspace: string; seq?: number }) {
    if (it.kind === 'thread' && it.seq) attentionGo(threadUrl(it.workspace, it.seq));
    else {
      lastOpenBubble.set(it.id);
      attentionGo(boardUrl(it.workspace));
    }
  }

  function back() {
    const to = takeAttentionReturn(api.me?.id ?? 'local', path) || (route.kind === 'thread' ? backTo.take() : '');
    if (to) {
      go(to);
      return;
    }
    // Always somewhere. It used to navigate only when there WAS a workspace, so
    // on an account that belongs to none — a fresh install, or the moment after
    // wiping one — every "← board" was a button that did nothing, and the
    // planner became a screen with no way out of it.
    go(isAll ? allUrl : current ? boardUrl(current.slug) : '/');
    loadBoard();
  }

  // ---- the workspaces in the column ----------------------------------------
  //
  // Founding one takes a name AND a slug: the slug is its address on disk — the
  // git repository's directory — so it is derived once here and never follows a
  // rename. A name changes on a Tuesday; a repository must not move with it.
  async function createWorkspace(team?: string) {
    // En «Todos los equipos» el equipo lo dice quien crea («Nuevo proyecto en
    // …»); el actual de las preferencias está escondido y no se adivina.
    if (!team && teams.viewing) {
      error = 'Elige en qué equipo nace el proyecto.';
      return;
    }
    const name = 'Proyecto nuevo';
    const slug = 'ws-' + Math.random().toString(36).slice(2, 8);
    try {
      const made = await api.createWorkspace(name, slug, team || teams.current);
      workspaces = [...workspaces, made];
      // Go to it. Which workspace is on screen is the address's answer now, so
      // a new one is somewhere you navigate rather than a variable you set.
      go(boardUrl(made.slug));
      return made.id; // the column names it in place
    } catch (e) {
      error = (e as Error).message;
    }
  }

  /** Mover un proyecto de equipo: el servidor exige a un lead global que
   *  lidere los dos. */
  async function moveWorkspace(id: string, team: string) {
    try {
      const out = await api.moveWorkspace(id, team);
      workspaces = workspaces.map((w) => (w.id === id ? { ...w, team: out.team } : w));
    } catch (e) {
      error = (e as Error).message;
    }
  }

  async function renameWorkspace(id: string, name: string) {
    try {
      const out = await api.renameWorkspace(id, name);
      // The slug does not change with the name, so the address stays valid.
      workspaces = workspaces.map((w) => (w.id === id ? out : w));
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // Deleting a workspace takes its rows with it — threads, bubbles, evidence —
  // because the relations cascade. The markdown survives on disk, in its repo,
  // which is the whole point of keeping it there; the board that indexed it does
  // not. That is not a click to honour without asking.
  let doomed = $state<Workspace | null>(null);

  async function deleteWorkspace(id: string) {
    doomed = workspaces.find((w) => w.id === id) ?? null;
  }

  async function reallyDelete() {
    const id = doomed?.id;
    doomed = null;
    if (!id) return;
    try {
      await api.deleteWorkspace(id);
      const gone = current?.id === id;
      workspaces = workspaces.filter((w) => w.id !== id);
      if (gone && workspaces[0]) go(boardUrl(workspaces[0].slug), true);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // What the server refused, said out loud. A rename that silently does nothing
  // is worse than one that fails.
  let error = $state('');
  /** la pregunta de turno. Una sola forma de preguntar en todo el producto. */
  let doom = $state<Doom>(null);

  // ---- making one -----------------------------------------------------------
  //
  // Right-click on the empty part of the board. Both need a NAME and nothing
  // else: a bubble needs an outcome too, but that is a sentence somebody writes
  // once they have opened it, not a second box at the door.
  let naming = $state<'bubble' | 'thread' | null>(null);
  let crew = $state(false);
  // Conectar un agente ya no copia la SESIÓN: lleva a Ajustes → Tokens, donde
  // se genera un token propio del agente y el prompt sale con él. La sesión
  // caducaba con el navegador y no se podía revocar sola.
  const connectAgent = () => go(settingsUrl('tokens'));
  let fresh = $state('');
  /** Which bubble a new thread goes into. A thread is work; a bubble is what
   *  the work is FOR, and one without the other is the row that later nobody
   *  can explain. Where a bubble can be missing entirely — nothing has been
   *  started here yet — the answer is to make that first, not to file work
   *  under nothing. */
  let intoBubble = $state('');
  const openBubbles = $derived((board?.bubbles ?? []).filter((b) => !b.closed));
  $effect(() => {
    if (naming === 'thread') intoBubble = openBubbles[0]?.id ?? '';
  });
  // The team's templates, offered when a thread is made; '' is the default.
  let templates = $state<ThreadTemplate[]>([]);
  let template = $state('');
  $effect(() => {
    if (naming !== 'thread' || !current?.team) return;
    template = '';
    api.teamTemplates(current.team).then((ts) => (templates = ts), () => (templates = []));
  });

  async function make() {
    const what = naming;
    const name = fresh.trim();
    if (!what || !name || !current) return;
    if (what === 'thread' && !intoBubble) return;
    naming = null;
    fresh = '';
    try {
      if (what === 'bubble') {
        await api.createBubble({ workspace: current.id, name });
        await loadBoard();
      } else {
        // Straight into it: what you just made is what you were about to write.
        const t = await api.createThread({ workspace: current.id, name, bubble: intoBubble, ...(template ? { template } : {}) });
        await loadBoard();
        go(threadUrl(current.slug, t.seq));
      }
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // The planner. A view like the others, and only for a lead: planning is the
  // strategic layer's job, and a screen full of verbs somebody cannot use reads
  // as a broken screen rather than as one that is not theirs.
  // Qué versión corre esto, para el pie de la columna.
  //
  // Sólo se enseña un número cuando ES un número. `git describe` en desarrollo
  // da `v1.0.0-12-gabc1234-dirty`, que como versión no es cierto —el binario no
  // es esa versión, es doce commits después de ella— así que ahí se dice `dev`,
  // que es la respuesta exacta a «¿qué estoy mirando?».
  let serverVersion = $state<Version>({ version: '', latest: '', stale: false, boot: false });

  /** En desarrollo, una versión nueva de mentira. Un servidor local nunca tiene
   *  una más nueva que él mismo, así que sin esto el badge coloreado y su
   *  tooltip sólo se verían en producción, el día que salga una. `?latest=off`
   *  enseña el badge normal. Sólo en `vite dev`: el build lo elimina. */
  function devLatest(v: Version): Version {
    if (!import.meta.env.DEV || v.stale) return v;
    if (new URLSearchParams(location.search).get('latest') === 'off') return v;
    return { ...v, latest: 'v9.9.9', stale: true };
  }
  const versionLabel = $derived(
    /^v\d+\.\d+\.\d+$/.test(serverVersion.version)
      ? serverVersion.version
      : serverVersion.version
        ? 'dev'
        : '',
  );


  const isLead = $derived(me?.role === 'lead');

  // Actualizar, desde la etiqueta.
  //
  // Se ofrece sólo si hay algo más nuevo Y esta instancia corre bajo el arranque
  // vigilante: sin él nadie puede deshacer una versión que no levante, y un
  // botón que no puede volver atrás es un botón que un día deja la instancia
  // caída sin nadie mirando.
  const canUpdate = $derived(serverVersion.stale && serverVersion.boot && isLead);
  // Por qué no se ofrece, cuando hay una más nueva y no se puede. El tooltip lo
  // dice en vez de callarlo: un aviso de versión nueva sin salida parece roto.
  const updateNote = $derived(
    !isLead
      ? 'la actualiza el lead del departamento'
      : !serverVersion.boot
        ? 'esta instancia no corre bajo el arranque vigilante'
        : '',
  );
  let updating = $state('');

  function askUpdate() {
    const to = serverVersion.latest;
    doom = {
      title: `¿Actualizar a ${to}?`,
      body:
        'Se descarga, se comprueba, se copia la base y el servidor se reinicia. ' +
        'Si la versión nueva no llega a contestar, vuelve sola a la de ahora — ' +
        'aunque volver devuelve el binario y no el esquema: una migración no se deshace.',
      verb: 'Actualizar',
      go: () => runUpdate(to),
    };
  }

  async function runUpdate(to: string) {
    updating = `actualizando a ${to}…`;
    try {
      await api.selfUpdate(to);
    } catch (e) {
      updating = '';
      error = (e as Error).message;
      return;
    }
    // Se espera a que el número cambie, que es la única señal honesta: el
    // servidor se va sin despedirse, así que durante unos segundos no contesta
    // nadie y eso NO es un fallo.
    const was = serverVersion.version;
    const until = Date.now() + 3 * 60 * 1000;
    while (Date.now() < until) {
      await new Promise((r) => setTimeout(r, 3000));
      const v = await api.version();
      if (v.version && v.version !== was) {
        serverVersion = v;
        updating = '';
        // La aplicación embebida cambió con el binario: lo que está dibujado es
        // de la versión anterior.
        location.reload();
        return;
      }
    }
    updating = '';
    error = `Pedí ${to}, y en tres minutos la instancia no cambió de versión. Mira el log del arranque.`;
  }


  /** El papel AQUÍ, que no es el mismo que el global: enlazar un repositorio lo
   *  hace el lead del workspace. Se relee al cambiar de workspace. */
  let hereLead = $state(false);
  $effect(() => {
    const ws = current;
    if (!ws) {
      hereLead = false;
      return;
    }
    api.myRole(ws.id).then((role) => (hereLead = role === 'lead'));
  });
  const openPlanner = () => go(plannerUrl);

  /** Salir: se deja de latir ANTES de tirar el token, o el latido siguiente
   *  llega sin credencial y se contesta con un 401 a nadie. */
  function signOut() {
    presence.stop();
    api.signOut();
    signedIn = false;
    me = null;
  }

  const openWiki = (page = '', replace = false) => current && go(wikiUrl(current.slug, page), replace);
  /** La dirección de un thread se hace del slug de SU workspace, que en el board
   *  de todos no es el de la pantalla — ahí no hay ninguno. Por eso cada fila
   *  viene diciendo de dónde es. */
  function openThread(t: ThreadHeat) {
    const slug = (board?.workspaces ?? []).find((w) => w.id === t.workspace)?.slug ??
      (current?.id === t.workspace ? current.slug : undefined);
    // Abierto desde el board: su vuelta es el board, aunque quedara anotada
    // otra de un hilo abierto antes desde el planeador.
    backTo.take();
    if (slug) go(threadUrl(slug, t.seq));
  }

  // ---- the omnibar -----------------------------------------------------------
  //
  // What the browser already holds answers instantly; what only the repository
  // knows is asked for after a pause. Both land in one list because "find the
  // thread called X" and "find where it says X" are the same question asked
  // with different confidence.
  let omni = $state(false);
  let found = $state<Hit[]>([]);
  let searching = $state(false);

  const items = $derived<Hit[]>([
    ...(board?.threads ?? []).map((t) => ({
      id: 't:' + t.id,
      kind: 'hilo',
      icon: bandFace(t.heat.lifecycle),
      title: t.name,
      hint: '#' + t.seq,
      group: 'Hilos',
    })),
    ...(board?.bubbles ?? []).map((b) => ({
      id: 'b:' + b.id,
      kind: 'burbuja',
      icon: bandFace(b.heat.lifecycle),
      title: b.name,
      hint: b.outcome,
      group: 'Burbujas',
    })),
  ]);

  const commands = $derived<Command[]>([
    // Making something comes first: it is the reason somebody opens this with
    // nothing in mind, and the right-click that also makes one is on a board
    // they may not be looking at.
    //
    // Los cuatro primeros necesitan saber DÓNDE aterrizan, así que en Todos no
    // se listan. Un comando que se ofrece y no hace nada enseña que la paleta no
    // es de fiar, y entonces deja de usarse para todo lo demás.
    ...(current && !readPlanning
      ? [
          { id: 'new-bubble', icon: '🫧', title: 'Nueva burbuja', hint: 'una agrupación de trabajo', run: () => (naming = 'bubble') },
          { id: 'new-thread', icon: '🧵', title: 'Nuevo hilo', hint: 'una unidad de trabajo', run: () => (naming = 'thread') },
          { id: 'wiki', icon: '📖', title: 'Abrir la wiki', hint: 'docs/', run: () => openWiki() },
          { id: 'people', icon: '👥', title: 'Personas de este proyecto', hint: 'invitar · roles', run: () => (crew = true) },
    ...(seesInv
      ? [{ id: 'inventory', icon: '🗄', title: 'Abrir el inventario', hint: 'VPS · dominios · servicios', run: () => go(inventoryUrl) }]
      : []),
        ]
      : []),
    { id: 'all', icon: '∗', title: 'Todos los proyectos', hint: 'un board · Shift+Tab', run: () => go(allUrl) },
    { id: 'planner', icon: '🗓', title: 'Abrir el planeador', hint: isLead ? 'inbox · calendario · secuencia' : 'sólo lectura · mi trabajo', run: openPlanner },
    { id: 'board', icon: '🫧', title: 'Volver al board', run: back },
    // The same three states the floating control cycles, named so they can be
    // reached directly: from the keyboard, picking is faster than cycling.
    { id: 'light', icon: '☀️', title: 'Tema claro', run: () => theme.set('light') },
    { id: 'dark', icon: '🌙', title: 'Tema oscuro', run: () => theme.set('dark') },
    { id: 'system', icon: '🌗', title: 'Tema automático', hint: 'como el sistema', run: () => theme.set('system') },
    { id: 'connect', icon: '🤖', title: 'Conectar tu IA', hint: 'MCP · genera un token', run: connectAgent },
    ...(features.sequence
      ? [{ id: 'sequence', icon: '🧭', title: 'Secuencia', hint: 'qué va ahora y qué sigue', run: () => go(sequenceUrl) }]
      : []),
    ...(features.roadmap
      ? [{ id: 'roadmap', icon: '🗺', title: 'Roadmap', hint: 'el calendario como un camino: quién va dónde', run: () => go(roadmapUrl) }]
      : []),
    { id: 'settings', icon: '⚙', title: 'Ajustes', hint: isLead ? 'flotabilidad · usuarios · mi usuario · tokens' : 'mi usuario · tokens', run: () => go(settingsUrl()) },
    { id: 'signout', icon: '🚪', title: 'Salir de la sesión', run: signOut },
  ]);

  // One request per pause, and the last one wins: an answer that arrives after
  // the query moved on is an answer to a question nobody is asking any more.
  let asked = 0;
  $effect(() => {
    readPlanning;
    asked++;
    found = [];
    searching = false;
  });
  async function query(q: string) {
    const mine = ++asked;
    if (readPlanning || !current || q.length < 2) {
      found = [];
      searching = false;
      return;
    }
    searching = true;
    try {
      const out = await api.search(current.id, q);
      if (mine !== asked || readPlanning) return;
      found = out.hits.map((h: { path: string; title: string; line: number; text: string }) => ({
        id: `p:${h.path}:${h.line}`,
        kind: h.path.startsWith('threads/') ? 'hilo' : 'página',
        icon: '¶',
        title: h.text,
        hint: `${h.path}:${h.line}`,
      }));
    } catch {
      if (mine === asked) found = [];
    } finally {
      if (mine === asked) searching = false;
    }
  }

  function pick(hit: Hit) {
    const [what, ...rest] = hit.id.split(':');
    const rest0 = rest.join(':');
    if (what === 't') {
      const t = board?.threads.find((x) => x.id === rest0);
      if (t) openThread(t);
    } else if (what === 'b') {
      // A bubble is not a screen: it is a place ON the board, and the board is
      // what shows whether it is floating or sunk.
      back();
      requestAnimationFrame(() =>
        document.getElementById('bw-' + rest0)?.scrollIntoView({ behavior: 'smooth', block: 'center' }),
      );
    } else if (what === 'p') {
      const file = rest0.slice(0, rest0.lastIndexOf(':'));
      // A hit inside a thread's document belongs to the thread, not to the wiki.
      // The path carries the seq the server derived it from, which is how the
      // one maps back to the other without a second round trip.
      const seq = Number(file.match(/^threads\/(\d+)-/)?.[1]);
      const t = seq ? board?.threads.find((x) => x.seq === seq) : undefined;
      if (t) openThread(t);
      else openWiki(file);
    }
  }

  // ⌘K from anywhere, including inside a thread. Not bound in the editor: there
  // ⌘K is CodeMirror's, and stealing a key from the thing that has focus is how
  // a shortcut becomes a surprise.
  //
  // Se escucha en CAPTURA. En la fase de burbuja, cualquiera que esté en medio y
  // llame a `stopPropagation` —un menú de Zag que quedó escuchando, una capa de
  // diálogo que no se desmontó— apagaba el atajo en toda la aplicación sin
  // dejar rastro: dejaba de funcionar y no había error que mirar. `isEditable`
  // es lo que sigue devolviendo la tecla a quien de verdad la necesita.
  function hotkeys(e: KeyboardEvent) {
    if ((e.metaKey || e.ctrlKey) && e.key?.toLowerCase() === 'k') {
      if (isEditable(e.target)) return;
      e.preventDefault();
      omni = true;
    }
  }

  function artifactDeleted(id: string) {
    if (route.kind==='artifact' && route.id===id) back();
  }

  /** Lo que se puede decir de un error, en orden de utilidad. Nunca vacío. */
  function crashText(error: unknown): string {
    const e = error as Error | undefined;
    const stack = e?.stack ?? '';
    const msg = e?.message ?? '';
    if (stack && msg && !stack.includes(msg)) return `${msg}\n\n${stack}`;
    return stack || msg || String(error) || 'sin detalle';
  }
</script>

<svelte:window onkeydowncapture={hotkeys} />


<!-- Estas pantallas ponen el tema en su HUD; el global quedaba debajo y
     dibujaba un segundo círculo (visible especialmente en el planeador). -->
{#if !(signedIn && ready && ['planner', 'thread', 'wiki', 'inventory'].includes(route.kind))}
  <ThemeToggle />
{/if}

<!-- Shift+Tab, para workspaces. Vuelve de v0 con la propiedad que lo hacía
     valer: el anillo va por RECENCIA con el actual primero, así que la segunda
     casilla es siempre de donde vienes — un toque para salir, uno para volver.

     Montado por encima de las pantallas y no dentro del board, porque cambiar de
     proyecto es algo que se piensa leyendo un thread tanto como mirando el
     board. Se apaga cuando otra cosa es dueña del teclado: el omnibar, un
     diálogo o el campo que está pidiendo un nombre tienen su propia idea de qué
     significa Tab. -->
{#if signedIn}
  <WorkspaceSwitcher
    workspaces={workspaces.map((w) => ({ id: w.id, slug: w.slug, name: w.name }))}
    current={isAll ? '' : (current?.slug ?? '')}
    enabled={!omni && !naming && !crew && !doomed}
    onpick={(url) => go(url)} />
{/if}

<!-- Una pantalla que se cae, lo dice.
     Hasta ahora un error al montar o desmontar una vista abortaba la
     actualización EN SILENCIO: el estado ya había cambiado —la dirección, por
     ejemplo— y el DOM se quedaba como estaba, así que el botón que provocó el
     cambio parecía no hacer nada. Un error que congela la interfaz sin decir
     nada cuesta una tarde; dicho en pantalla, cuesta un minuto. -->
<svelte:boundary onerror={(e: unknown) => (crash = e)}>
{#if route.kind === 'planner' && isLead && !route.inboxOnly && teams.viewing}
  <!-- El planeador es de UN equipo: sus objetivos, su calendario, su inbox y
       su secuencia, y todo lo que se escribe ahí va a ese equipo. Desde
       «Todos los equipos» escribiría en uno que nadie eligió, así que se pide. -->
  <div class="mx-auto max-w-md p-6 sm:pt-16">
    <button class="btn btn-sm preset-tonal-surface mb-4" onclick={back}>← volver</button>
    <div class="card glass p-4">
      <h1 class="display mb-2 text-xl">El planeador es de un equipo</h1>
      <p class="muted mb-4 text-sm">
        Estás en <b>Todos los equipos</b>, que es una vista para leer. Para planear, entra a uno:
        lo que escribas ahí queda en ese equipo.
      </p>
      <div class="flex flex-wrap gap-2">
        {#each teams.sharedTeams as t (t.id)}
          <button class="btn btn-sm preset-tonal-primary" onclick={() => teams.set(t.id)}>Entrar a {t.name}</button>
        {/each}
      </div>
    </div>
  </div>
{:else if route.kind === 'planner' && isLead && !route.inboxOnly}
  <!-- The strategic layer gets a screen, not a tab inside the operative one —
       and no workspace: the plan is the department's, not this project's. -->
  <Planner
    sequenceEnabled={features.sequence}
    grillme={!!features.grillme}
    onback={back}
    onsearch={() => (omni = true)}
    onopenthread={(slug, seq) => {
      // Volver de ese hilo trae de vuelta al planeador, no al board.
      backTo.set(plannerUrl);
      go(threadUrl(slug, seq));
    }}
    onopenboard={(slug) => {
      backTo.set(plannerUrl);
      go(boardUrl(slug));
    }} />
{:else if route.kind === 'planner' && signedIn}
  <!-- Participation and personal Inbox are projected by /api/planner/read. -->
  <ReadPlanner
    inboxOnly={route.inboxOnly}
    sequenceEnabled={features.sequence}
    grillme={!!features.grillme}
    onback={back}
    onsearch={() => (omni = true)}
    onopenartifact={(id) => attentionGo(artifactUrl(id))}
    onopenthread={(slug, seq) => { backTo.set(route.kind === 'planner' && route.inboxOnly ? readonlyInboxUrl : plannerUrl); go(threadUrl(slug, seq)); }}
    onopenboard={(slug) => { backTo.set(route.kind === 'planner' && route.inboxOnly ? readonlyInboxUrl : plannerUrl); go(boardUrl(slug)); }} />
{:else if route.kind === 'settings' && signedIn && me}
  <!-- Como el planeador: su propia barra y su vuelta. La tab va en la
       dirección, y cambiarla REEMPLAZA la entrada: el botón de atrás vuelve al
       board, no recorre las tabs una por una. -->
  <Settings
    {me}
    tab={route.tab}
    features={globalFeatures}
    onfeatures={(f) => (globalFeatures = f)}
    onback={back}
    ontab={(t) => go(settingsUrl(t), true)}
    onme={(p) => (me = p)} />
{:else if route.kind === 'inventory' && signedIn}
  <!-- Guardado en la DIRECCIÓN y no sólo en la fila del sidebar: esconder un
       lugar no es cerrarlo, y un enlace pegado en un chat es exactamente cómo se
       entra a una pantalla que no es tuya. Quien no lo tiene asignado ve una
       galería vacía porque el servidor no le manda nada — así que además se lo
       decimos. -->
  <Inventory onback={back} onsearch={() => (omni = true)} canWrite={isLead} />
{:else if route.kind === 'prompts' && signedIn}
  <!-- Todo lo que se le dice a la IA: los AGENTS.md, los prompts del binario y
       la descripción de cada tool. El lead edita; los demás leen lo que su
       agente recibe. Cambiar de prompt REEMPLAZA la entrada del historial. -->
  <PromptsView
    key={route.key}
    onback={back}
    onsearch={() => (omni = true)}
    onpick={(k) => go(promptsUrl(k), true)} />
{:else if route.kind === 'artifact' && signedIn}
  <!-- Un artefacto efímero, donde se contesta. Su propia pantalla y su propia
       dirección: es el enlace que el agente le da a la persona. -->
  <ArtifactView id={route.id} onback={back} />
{:else if route.kind === 'thread'}
  <!-- Full screen: the thread carries its own bar, and the board behind it is
       noise while reading. It is resolved from the address, so this is also
       what a pasted link lands on — and while the board is on its way there is
       nothing to draw but the wait. -->
  {#if open && current}
    <Thread
      thread={open}
      workspace={current}
      onback={back}
      onchanged={loadBoard}
      onnavigate={(url) => go(url)}
      onsearch={() => (omni = true)} />
  {:else if loadingBoard || !board}
    <Loading viewport />
  {:else}
    <p class="card glass m-6 p-4 text-sm">
      No hay un hilo #{route.seq} en {current?.name ?? 'este proyecto'}.
      <button class="link" onclick={back}>volver al board</button>
    </p>
  {/if}
{:else if route.kind === 'wiki' && current}
  <!-- The wiki wears the thread's shell: same bar, same way back. -->
  <Wiki
    workspace={current}
    path={route.page}
    onback={back}
    onopen={(page) => openWiki(page)}
    onsearch={() => (omni = true)} />
{:else if !ready}
  <Loading viewport />
{:else if !signedIn}
  <SignIn onDone={boot} />
{:else}
  <Shell
    items={sorted.map((w) => ({ id: w.id, name: w.name, hint: w.slug, hot: burning[w.id] ?? 0, life: projectBuoyancy[w.id]?.life ?? 'dormant', warmAt: projectBuoyancy[w.id]?.at ?? '', team: w.team, shared: teams.shared(w) }))}
    pins={[
      // Todos ARRIBA DEL LISTADO: es el board entero, y los workspaces que
      // siguen son sus partes — leerlo como el primero de ellos dice esa
      // relación, y al pie decía que era otra clase de cosa. El planeador y el
      // inventario sí lo son, y se quedan abajo.
      { id: 'all', name: 'Todos', face: '∗', href: allUrl, top: true },
      // Junto a Todos: también es una vista de TODO, sólo que en el orden en
      // que se ejecuta. Cada quien la ve con su alcance.
      // Tu lienzo personal: arriba, con lo que se mira a diario, y antes de la
      // secuencia del departamento porque es lo tuyo.
      ...(spaceOn ? [{ id: 'space', name: 'Mi espacio', face: '📌', href: spaceUrl, top: true }] : []),
      ...(features.sequence ? [{ id: 'sequence', name: 'Secuencia', face: '🧭', href: sequenceUrl, top: true }] : []),
      ...(features.roadmap ? [{ id: 'roadmap', name: 'Roadmap', face: '🗺', href: roadmapUrl, top: true }] : []),
      { id: 'flow', name: 'Flujo', face: '📈', href: flowUrl, top: true },
      // El planeador escribe en UN equipo: desde «Todos los equipos» no hay
      // cuál, así que se ve pero no se elige.
      { id: 'planner', name: 'Planeador', face: '🗓', href: plannerUrl, off: teams.viewing ? 'entra a un equipo' : undefined },
      ...(seesInv && features.inventory ? [{ id: 'inventory', name: 'Inventario', face: '🗄', href: inventoryUrl }] : []),
      // La forma de trabajar que leen los agentes: el lead edita la de cada rol.
      // Quien opera ve sólo el suyo, para leerlo.
      // Todo lo que se le dice a la IA, en una sola entrada.
      { id: 'prompts', name: 'Prompts', face: '📜', href: promptsUrl() },
      { id: 'connect', name: 'Conectar tu IA', face: '🤖', href: settingsUrl('tokens') },
      { id: 'settings', name: 'Ajustes', face: '⚙', href: settingsUrl() },
    ]}
    pinned={route.kind === 'space'
      ? 'space'
      : route.kind === 'planner'
      ? 'planner'
      : route.kind === 'sequence'
        ? 'sequence'
        : route.kind === 'roadmap'
        ? 'roadmap'
        : route.kind === 'flow'
        ? 'flow'
        : route.kind === 'inventory'
        ? 'inventory'
        : route.kind === 'prompts'
        ? 'prompts'
        : isAll
          ? 'all'
          : ''}
    onpin={(id) =>
      go(
        id === 'all'
          ? allUrl
          : id === 'sequence'
            ? sequenceUrl
          : id === 'roadmap'
            ? roadmapUrl
          : id === 'flow'
            ? flowUrl
          : id === 'space'
            ? spaceUrl
            : id === 'inventory'
              ? inventoryUrl
              : id === 'prompts'
              ? promptsUrl()
              : id === 'connect'
                ? settingsUrl('tokens')
              : id === 'settings'
                ? settingsUrl()
                : plannerUrl,
      )}
    onsignout={signOut}
    current={route.kind === 'sequence' || route.kind === 'roadmap' || route.kind === 'flow' || route.kind === 'space' ? '' : (current?.id ?? '')}
    label="Proyectos"
    newLabel="Nuevo proyecto"
    version={updating || versionLabel}
    latest={serverVersion.stale && !updating ? serverVersion.latest : ''}
    {updateNote}
    onversion={canUpdate ? askUpdate : undefined}
    bind:pane={paneEl}
    onselect={(id) => {
      const w = workspaces.find((x) => x.id === id);
      if (w) go(boardUrl(w.slug));
    }}
    onrename={renameWorkspace}
    ondelete={deleteWorkspace}
    oncreate={createWorkspace}
    teamList={teams.list}
    team={teams.current}
    allTeams={teams.canAll}
    viewingAll={teams.viewing}
    createIn={teams.viewing ? teams.sharedTeams : []}
    onteam={(id) => {
      if (id === ALL_TEAMS) teams.showAll(true);
      else teams.set(id);
      // Sólo una pantalla de UN proyecto se queda sin piso al cambiar de equipo.
      // Roadmap, Secuencia y Mi espacio siguen al equipo: se quedan donde están
      // (`current` cae a `workspaces[0]` también ahí, y no cuenta).
      if (current && 'slug' in route && route.slug && !teams.inScope(current)) go(allUrl);
    }}
    onmove={me?.role === 'lead' ? moveWorkspace : undefined}>
    {#if route.kind === 'space' && me && spaceOn}
      {#key me.id}<PersonalSpace workspaces={sorted} />{/key}
    {:else if route.kind === 'flow' && me}
      <Flow onopen={(slug, seq) => { backTo.set(flowUrl); go(threadUrl(slug, seq)); }} />
    {:else if route.kind === 'roadmap' && me && features.roadmap}
      <Roadmap
        onTeams={teams.viewing ? teamsWith(globalFeatures, teams.sharedTeams, 'roadmap') : undefined}
        onopenboard={(slug) => { backTo.set(roadmapUrl); go(boardUrl(slug)); }}
        onopen={(slug, seq) => { backTo.set(roadmapUrl); go(threadUrl(slug, seq)); }} />
    {:else if route.kind === 'sequence' && me && features.sequence}
      <SequenceView
        {me}
        onTeams={teams.viewing ? teamsWith(globalFeatures, teams.sharedTeams, 'sequence') : undefined}
        onopenboard={(slug) => { backTo.set(sequenceUrl); go(boardUrl(slug)); }}
        onopen={(slug, seq) => {
          backTo.set(sequenceUrl);
          go(threadUrl(slug, seq));
        }} />
    {:else if current || isAll}
      <Board
        workspace={current}
        board={scopedBoard}
        onOpen={openThread}
        onreload={loadBoard}
        onnew={(what) => (naming = what)}
        scroller={paneEl} />
    {:else}
      <!-- Belonging to nothing yet is a normal state, not a wizard. Founding a
           workspace used to be the ONLY way past this screen, which said the
           opposite of what a workspace is: a body of work people are invited
           into. So the shell stays, the column is empty, and both moves are on
           the table — start one, or wait to be let into somebody else's. -->
      <div class="mx-auto max-w-md p-6 sm:pt-16">
        <h1 class="display mb-2 text-2xl">Todavía no estás en ningún proyecto</h1>
        <p class="muted mb-5 text-sm">
          Un proyecto es un cuerpo de trabajo: sus burbujas, sus hilos y su wiki. Puedes
          empezar uno — quien lo funda queda como su lead — o pedirle a alguien que ya tenga el
          suyo que te invite desde <Icon of="people" />.
        </p>
        <NewWorkspace onDone={boot} />
      </div>
    {/if}

    <!-- Dónde vive el código: la esquina de abajo a la izquierda DEL PANE.
         Enfrente de la HUD, y dentro del board — fija contra la ventana se
         dibujaba encima de la columna de proyectos. Sólo con un workspace
         abierto: un repositorio pertenece a uno, y en TODOS no hay cuál
         enseñar. -->
    {#snippet corner()}
      <div class="corner-dock">
        {#if current && route.kind !== 'sequence' && route.kind !== 'roadmap' && route.kind !== 'flow' && route.kind !== 'space'}
          {#if features.code}<Repos workspace={current} canWrite={hereLead} />{/if}
        {/if}
        {#if features.artifacts}<ArtifactOrb docked onopen={(id) => attentionGo(artifactUrl(id))} onmore={() => attentionGo(readonlyInboxUrl)} ondeleted={artifactDeleted} />{/if}
        <FuryOrb onopen={openFury} />
        <ThreadPins left onopen={attentionGo} />
      </div>
    {/snippet}
  </Shell>

  <!-- The verbs that live over the page rather than in it. The theme button
       holds the corner and these pack to its left — a row rather than fixed
       slots, because this screen has no planner and a reserved empty place
       reads as a button that failed to draw. -->
  <Presence people={presence.around} me={api.me?.id ?? ''} />


  <div class="floats">
  {#if current}<People hover bind:open={crew} workspace={current} onchanged={loadBoard} />{/if}


  <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
    <Tooltip.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <button class="float-btn search-btn" {...attributes} onclick={() => (omni = true)}>
          <Icon of="search" size="1.6rem" tint />
        </button>
      {/snippet}
    </Tooltip.Trigger>
    <Portal>
      <Tooltip.Positioner><Tooltip.Content>Buscar · ⌘K</Tooltip.Content></Tooltip.Positioner>
    </Portal>
  </Tooltip>

  <!-- La wiki es de UN workspace. En Todos no hay cuál abrir, así que el botón
       no está: uno que no puede contestar «de quién» es un botón que al pulsarlo
       no hace nada, que es peor que su ausencia. -->
  {#if current}
    <Tooltip positioning={{ placement: 'top' }} openDelay={120} closeDelay={60}>
      <Tooltip.Trigger>
        {#snippet element(attributes: Record<string, unknown>)}
          <button class="float-btn wiki-btn" {...attributes} onclick={() => openWiki()}>
            <Icon of="book" size="1.6rem" tint />
          </button>
        {/snippet}
      </Tooltip.Trigger>
      <Portal>
        <Tooltip.Positioner>
          <Tooltip.Content>Wiki de {current.name}</Tooltip.Content>
        </Tooltip.Positioner>
      </Portal>
    </Tooltip>
  {/if}
  </div>


  <!-- Signing out is not a floating button: it is rare, and a rare verb next to
       the two you press all day is the one you press by accident. It lives in
       the omnibar, behind `/`. -->
{/if}

<!-- Lo que se está pensando ahora, en todas las pantallas: un artefacto es del
     departamento, no de un workspace. Fuera de la cadena de pantallas a
     propósito, para que ninguna se olvide de dibujarlo. -->
<!-- En las pantallas del shell vive en su esquina, junto al cubo; en las que
     no tienen esquina (planeador, hilo, artefacto, ajustes) flota sobre el
     botón del tema. -->
<!-- No lo llevan el planeador (su esquina es de la HUD y de Grill Me) ni las
     pantallas que son un documento —hilo, wiki, prompts, artefacto—: ahí se lee,
     y la esquina se la comía el cerebro, la furia y los pines. -->
{#if signedIn && ready && !onShell && !['planner', 'thread', 'wiki', 'prompts', 'artifact'].includes(route.kind)}
  <div class="attention-dock">
    {#if features.artifacts}<ArtifactOrb docked onopen={(id) => attentionGo(artifactUrl(id))} onmore={() => attentionGo(readonlyInboxUrl)} ondeleted={artifactDeleted} />{/if}
    <FuryOrb onopen={openFury} />
    <ThreadPins thread={route.kind === 'thread' && open ? { id: open.id, name: open.name } : undefined} onopen={attentionGo} />
  </div>
{/if}

  {#snippet failed(error: unknown, reset: () => void)}
    <div class="crash" role="alert">
      <h1 class="display text-xl">Algo se rompió al dibujar esta pantalla</h1>
      <!-- Mensaje Y pila, y lo que sea si no hay ninguno de los dos. Esto
           imprimía sólo `stack`, y hay errores que no traen —los que lanza el
           propio Svelte, por ejemplo—, así que la pantalla de error salía en
           blanco: lo único que no puede hacer una pantalla de error. -->
      <pre>{crashText(error)}</pre>
      <div class="flex gap-2">
        <button class="btn btn-sm preset-tonal-surface" onclick={reset}>Reintentar</button>
        <button class="btn btn-sm preset-filled-primary-500" onclick={() => location.reload()}>
          Recargar
        </button>
      </div>
    </div>
  {/snippet}
</svelte:boundary>

<Confirm bind:ask={doom} />

{#if naming}
  <Dialog open onOpenChange={() => (naming = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-sm space-y-4 p-5 shadow-xl">
          <Dialog.Title class="text-lg font-bold">
            {naming === 'bubble' ? 'Nueva burbuja' : 'Nuevo hilo'}
          </Dialog.Title>
          <Dialog.Description class="muted text-sm">
            {naming === 'bubble'
              ? 'Una agrupación durable de trabajo relacionado. Su outcome se escribe dentro.'
              : 'Una unidad ejecutable de trabajo. Su documento se escribe dentro.'}
          </Dialog.Description>

          {#if naming === 'thread' && !openBubbles.length}
            <!-- Refused, and told why. A thread with no bubble is work nobody
                 can say the purpose of, and it would not even appear on the
                 board — which draws bubbles, not loose threads. -->
            <p class="muted text-sm">
              No hay ninguna burbuja abierta en {current?.name ?? 'este proyecto'}, y un hilo vive
              dentro de una. Crea la burbuja primero: es la que dice para qué es el trabajo.
            </p>
            <div class="flex justify-end gap-2">
              <button class="btn btn-sm preset-tonal-surface" onclick={() => (naming = null)}>Cancelar</button>
              <button class="btn btn-sm preset-filled-primary-500" onclick={() => (naming = 'bubble')}>
                Nueva burbuja
              </button>
            </div>
          {:else}
            <form onsubmit={(e) => { e.preventDefault(); make(); }}>
              <input
                class="input"
                placeholder="¿Cómo se llama?"
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                bind:value={fresh} {@attach limited(naming === 'thread' ? 'threads.name' : 'bubbles.name')}
                {@attach (el: HTMLInputElement) => el.focus()} />

              {#if naming === 'thread'}
                <p class="cap mt-4">¿En qué burbuja?</p>
                <ul class="pick">
                  {#each openBubbles as b (b.id)}
                    <li>
                      <button
                        type="button"
                        class="one"
                        class:on={intoBubble === b.id}
                        onclick={() => (intoBubble = b.id)}>
                        <Icon of={bandFace(b.heat.lifecycle)} tint />
                        {b.name}
                      </button>
                    </li>
                  {/each}
                </ul>
                {#if templates.length}
                  <p class="cap mt-4">¿Con qué plantilla?</p>
                  <ul class="pick">
                    {#each templates as tp (tp.id)}
                      <li>
                        <button type="button" class="one"
                          class:on={template === tp.name || (!template && tp.is_default)}
                          onclick={() => (template = tp.name)}>{tp.name}{tp.is_default ? ' · por defecto' : ''}</button>
                      </li>
                    {/each}
                    <li>
                      <button type="button" class="one" class:on={template === 'none' || (!template && !templates.some((x) => x.is_default))}
                        onclick={() => (template = 'none')}>En blanco</button>
                    </li>
                  </ul>
                {/if}
              {/if}

              <div class="mt-4 flex justify-end gap-2">
                <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (naming = null)}>
                  Cancelar
                </button>
                <button
                  class="btn btn-sm preset-filled-primary-500"
                  disabled={!fresh.trim() || (naming === 'thread' && !intoBubble)}>Crear</button>
              </div>
            </form>
          {/if}
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if doomed}
  <Dialog open onOpenChange={() => (doomed = null)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-center justify-center p-4"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-md space-y-4 p-5 shadow-xl">
          <Dialog.Title class="text-lg font-bold">¿Eliminar «{doomed.name}»?</Dialog.Title>
          <Dialog.Description class="muted text-sm">
            Se van con él sus burbujas, sus hilos y su evidencia. Los documentos
            siguen en el repositorio en disco — para eso están ahí —, pero el
            tablero que los ordenaba no vuelve.
          </Dialog.Description>
          <div class="flex justify-end gap-2">
            <button class="btn btn-sm preset-tonal-surface" onclick={() => (doomed = null)}>Cancelar</button>
            <button class="btn btn-sm preset-filled-error-500" onclick={reallyDelete}>Eliminar</button>
          </div>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if error}
  <!-- What the server refused. Fixed at the top rather than in the pane: the
       refusal belongs to the action, and the pane may have scrolled since. -->
  <div class="err" role="alert">
    <span>{error}</span>
    <button onclick={() => (error = '')} aria-label="cerrar">×</button>
  </div>
{/if}

<!-- Outside the branches on purpose: ⌘K has to answer on the board, inside a
     thread and inside the wiki, and a field that only exists on one screen is a
     field people stop reaching for. -->
<!-- La bienvenida, una vez, a quien llega nuevo. Fuera de las ramas: se pide
     también desde Ajustes, que no vive en el Shell. -->
{#if signedIn && ready && onboarding.open}
  <Onboarding
    lead={me?.role === 'lead' || teams.list.some((t) => t.role === 'lead')}
    role={me?.role === 'lead' ? 'global' : teams.list.some((t) => t.role === 'lead') ? 'team' : 'member'}
    fury={!!globalFeatures.fury}
    onconnect={() => go(settingsUrl('tokens'))} />
{/if}

{#if signedIn && current}
  <Omnibar bind:open={omni} {items} {found} {commands} {searching} onquery={query} onpick={pick} />
{/if}

<style>
  .attention-dock { position: fixed; right: 1rem; bottom: 4.1rem; z-index: var(--z-chrome); display: flex; align-items: center; gap: 0.5rem; }
  .attention-dock :global(.orb.docked .fan) { left: auto; right: 0; padding: 0.35rem 0 0.5rem 3rem; align-items: flex-end; }
  /* El accidente, legible: encima de todo, con el rastro completo. */
  .crash {
    position: fixed;
    inset: 0;
    z-index: 9999;
    display: flex;
    flex-direction: column;
    gap: 0.8rem;
    padding: 2rem;
    overflow: auto;
    background: var(--surface-solid);
    color: var(--text);
  }
  .crash pre {
    margin: 0;
    padding: 0.8rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.78rem;
    white-space: pre-wrap;
  }


  .cap { color: var(--faint); font-size: 0.7rem; font-weight: 700; letter-spacing: 0.03em; }
  .pick {
    display: flex;
    flex-direction: column;
    gap: 0.25rem;
    max-height: 40vh;
    overflow-y: auto;
    margin: 0.35rem 0 0;
    padding: 0;
    list-style: none;
  }
  .one {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    width: 100%;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 9px;
    background: transparent;
    color: var(--muted);
    text-align: left;
    font-size: 0.9rem;
  }
  .one:hover { background: var(--hover); color: var(--text); }
  .one.on { border-color: var(--accent, var(--line)); color: var(--text); font-weight: 600; }

  .err {
    position: fixed;
    top: 1rem;
    left: 50%;
    transform: translateX(-50%);
    z-index: var(--z-toast);
    display: flex;
    align-items: center;
    gap: 0.75rem;
    max-width: min(92vw, 520px);
    padding: 0.6rem 0.8rem;
    border: 1px solid var(--color-error-500);
    border-radius: 12px;
    background: var(--surface-solid);
    color: var(--text);
    font-size: 0.85rem;
    box-shadow: 0 8px 24px rgb(0 0 0 / 0.22);
  }
  .err button { color: var(--faint); font-size: 1rem; line-height: 1; }
</style>
