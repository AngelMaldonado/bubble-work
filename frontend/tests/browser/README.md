# Browser tests with fixtures

These scripts drive the Spanish UI, so the labels they look for (and the ones quoted below) are the Spanish catalogue's.

## Regression: people without a name

`people.mjs` runs against the real app but intercepts **every** `/api/` request with made-up data. It needs no accounts, reads no dev users, and no assignment reaches the server. It only accepts a local URL.

It uses the Playwright/Chromium of the test environment; it adds no dependency to the product. With Playwright available to Node:

```sh
node frontend/tests/browser/people.mjs http://localhost:5173
```

It also accepts an already installed Playwright module and executable as arguments (they are not credentials):

```sh
node frontend/tests/browser/people.mjs \
  http://localhost:5173 \
  /path/to/env/node_modules/playwright/index.mjs \
  /path/to/chromium \
  --source
```

- Without `--source`: Todos, open the drawer, switch to a project, search for the «sin nombre» fallback, select the person by id, and switch teams. Also works against a freshly built binary on a fixture port.
- With `--source` (Vite): it also mounts `BubbleDrawer` directly with an option whose `name` is missing. First it proves the crash by swapping the filter for the previous expression **in that browser only**; then it proves the current component can search for and select that option. Repository files and the server are not reverted.
- This test does not claim to reproduce the session/log of the original screenshot. Simply opening Todos did not crash the previous bundle: its non-editable picker may not evaluate that derived value.

Normalisation, search, repeated identities and the failing expression are also covered by `bun test tests/people.test.ts`, inside `just test`. The browser run is manual: it is not part of `just test` and does not require installing a browser to work on Go only.

## Creating a team in Settings

`teams.mjs` mounts the real `SettingsTeams.svelte` in Vite with a mocked API: it creates a team and adds a person to it. It reproduces the `props_invalid_value` reported when creating a team: the «Agregar a alguien…» picker bound `adding[t.id]`, which is `undefined` for a newly created team, to a prop with a default value. The optional fourth argument mounts a different component path; that is how the previous version (a temporary copy from `git show HEAD:…`, deleted afterwards), which fails, was compared with the current one, which passes.

```sh
node frontend/tests/browser/teams.mjs http://localhost:5173 /path/playwright/index.mjs /path/to/chromium
```

## All teams

`allteams.mjs` runs against the real app in Vite with **all** of `/api/` intercepted: a global lead with two shared teams and a personal one. It checks that the picker offers the view, that the board is requested with `scope=shared` and shows nothing personal (not even in the sidebar), that «Todos» is not written to `prefs.team`, that the menu only offers «Nuevo proyecto en <team>», that `/secuencia` is a single canvas whose title picks the team without touching the preference (and remembers it after a reload), that «Entrar a» does change it, that the view survives a reload, and that the planner asks you to enter a team.

```sh
node frontend/tests/browser/allteams.mjs http://localhost:5173 /path/playwright/index.mjs /path/to/chromium
```

The server-side trimming and its 403/400 are tested separately, in the live suite (`just test`).

## Blobs view

`blobs.mjs` runs against the real app in Vite with **all** of `/api/` intercepted (any unexpected route, or a request for `contexts`, fails the test): a global lead with two shared teams, a personal one, and threads with already indexed tags. It checks the bottom bar (Burbujas/Hilos × Blobs/Flotabilidad and «Incluir cerradas»): that each thread lands in the blob of its first tag and each bubble in its threads' most common one, that the same tag in two teams is a single blob and nothing personal shows in Todos, edges, no fury ring, canvas cursors, the drawer opened from the graph without a context picker, closed ones not moving nodes, opening a loose thread, preferences after a reload, Settings without Contexts, and mobile without horizontal scroll.

```sh
node frontend/tests/browser/blobs.mjs http://localhost:5173 /path/playwright/index.mjs /path/to/chromium
```

It does not test the index or permissions: the API is mocked. Reading the frontmatter, classifying without heat or pulse, and a client not writing the index are in the live suite. On failure it leaves `/tmp/bw-blobs-failure.png`.
