# Pruebas de navegador con fixtures

## Regresión de personas sin nombre

`people.mjs` corre contra la app real, pero intercepta **todas** las peticiones `/api/` con datos inventados. No requiere cuentas, no consulta usuarios del dev y ninguna asignación llega al servidor. Sólo acepta una URL local.

Usa Playwright/Chromium del entorno de pruebas; no añade una dependencia al producto. Con Playwright disponible para Node:

```sh
node frontend/tests/browser/people.mjs http://localhost:5173
```

También acepta el módulo de Playwright y el ejecutable ya instalados, como argumentos (no son credenciales):

```sh
node frontend/tests/browser/people.mjs \
  http://localhost:5173 \
  /ruta/al/entorno/node_modules/playwright/index.mjs \
  /ruta/a/chromium \
  --source
```

- Sin `--source`: Todos, abrir cajón, pasar a proyecto, buscar el respaldo «sin nombre», seleccionar la persona por su id y cambiar de equipo. Sirve también contra un binario recién construido en un puerto de fixture.
- Con `--source` (Vite): además monta `BubbleDrawer` directamente con una opción cuyo `name` falta. Primero demuestra el crash al sustituir **sólo en ese navegador** el filtro por la expresión anterior; después demuestra que el componente actual permite buscar/seleccionar esa opción. Los archivos del repositorio y el servidor no se revierten.
- Esta prueba no afirma haber reproducido la sesión/registro de la captura original. La apertura simple de Todos no hizo caer el bundle anterior: su selector no editable puede no evaluar ese derivado.

La normalización, búsquedas, identidades repetidas y la expresión que fallaba también están cubiertas por `bun test tests/people.test.ts`, dentro de `just check`. El recorrido de navegador es manual: no forma parte de `just check` ni exige instalar un navegador para trabajar sólo en Go.

## Crear un equipo en Ajustes

`teams.mjs` monta el `SettingsTeams.svelte` real en Vite con la API simulada: crea un equipo y le agrega a una persona. Reproduce el `props_invalid_value` reportado al crear un equipo: el selector «Agregar a alguien…» enlazaba `adding[t.id]`, que para un equipo recién creado es `undefined`, a un prop con valor por defecto. El cuarto argumento opcional monta otra ruta del componente; así se comparó contra la versión anterior (copia temporal desde `git show HEAD:…`, borrada después), que falla, frente a la actual, que pasa.

```sh
node frontend/tests/browser/teams.mjs http://localhost:5173 /ruta/playwright/index.mjs /ruta/a/chromium
```

## Todos los equipos

`allteams.mjs` corre contra la app real en Vite con **toda** `/api/` interceptada: un lead global con dos equipos compartidos y uno personal. Comprueba que el selector ofrece la vista, que el tablero se pide con `scope=shared` y no enseña lo personal (ni en la columna), que «Todos» no se escribe en `prefs.team`, que el menú sólo ofrece «Nuevo proyecto en <equipo>», que `/secuencia` es un solo lienzo cuyo título elige el equipo sin tocar la preferencia (y lo recuerda tras recargar), que «Entrar a» sí la cambia, que la vista sobrevive una recarga y que el planeador pide entrar a un equipo.

```sh
node frontend/tests/browser/allteams.mjs http://localhost:5173 /ruta/playwright/index.mjs /ruta/a/chromium
```

El recorte del servidor y su 403/400 se prueban aparte, en el live suite (`just test`).

## Vista de blobs

`blobs.mjs` corre contra la app real en Vite con **toda** `/api/` interceptada (cualquier ruta no prevista, o pedir `contexts`, falla la prueba): un lead global con dos equipos compartidos, uno personal e hilos con tags ya indexados. Comprueba la barra de abajo (Burbujas/Hilos × Blobs/Flotabilidad e «Incluir cerradas»): que cada hilo cae en el blob de su primer tag y cada burbuja en el más común de sus hilos, que el mismo tag de dos equipos es un solo blob y nada personal aparece en Todos, aristas, sin aro de furia, cursores de lienzo, cajón desde el grafo sin selector de contexto, cerradas sin mover nodos, abrir un hilo suelto, preferencias tras recarga, Ajustes sin Contextos y móvil sin scroll horizontal.

```sh
node frontend/tests/browser/blobs.mjs http://localhost:5173 /ruta/playwright/index.mjs /ruta/a/chromium
```

No prueba el índice ni los permisos: la API es simulada. Leer el frontmatter, clasificar sin calor ni pulso y que un cliente no escriba el índice están en el live suite. Si falla, deja `/tmp/bw-blobs-failure.png`.
