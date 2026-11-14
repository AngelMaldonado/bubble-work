<script lang="ts">
  import Icon from './Icon.svelte';
  // Funciones: qué partes del producto tiene encendidas el departamento.
  //
  // Encender o apagar es del lead global, y lo nota todo el departamento a la
  // vez. Apagar no borra nada: los datos se quedan y volver a encender trae las
  // cosas como estaban.
  import { Switch } from '@skeletonlabs/skeleton-svelte';
  import { api, type Features } from '../lib/api';
  import { TEAM_FEATURES } from '../lib/features';

  let { features, onfeatures }: { features: Features; onfeatures?: (f: Features) => void } = $props();

  let saving = $state(false);
  let error = $state('');

  async function set(fields: Partial<Omit<Features, 'id' | 'updated'>>) {
    if (!features.id) return;
    saving = true;
    error = '';
    try {
      onfeatures?.(await api.setFeatures(features.id, fields));
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">
    Partes del producto que el departamento puede encender o apagar. Apagar no borra nada: al
    volver a encenderla, todo está como se dejó.
  </p>
  <p class="set-lead">
    Todo menos Mi espacio es de cada equipo: aquí se elige el valor por defecto, y cada equipo puede
    encenderlo o apagarlo por su cuenta en Ajustes → Equipos. Apagada, una función tampoco le llega a
    los agentes: sus tools no aparecen. Mi espacio es de cada persona y vale para todos.
  </p>

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}
  {#if !features.id}
    <p class="set-err">No hay fila de funciones en el servidor: falta aplicar la migración.</p>
  {/if}

  <div class="set-card">
    <div class="feature">
      <Switch
        checked={features.space !== false}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ space: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="pin" tint /> Mi espacio</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        Un lienzo personal de post-its: notas, imágenes y enlaces a proyectos, sólo para quien las
        escribe. Encendido aparece como «Mi espacio» en la columna. Apagarlo no borra ninguna nota.
      </p>
    </div>
    <div class="feature">
      <Switch
        checked={features.sequence}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ sequence: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="compass" tint /> Secuencia de ejecución</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        Una sola línea con el orden en que el departamento ejecuta los hilos, con pasos en
        paralelo, que se recorre sola al terminar hilos. Encendida aparece como panel del planeador,
        como «Secuencia» en la columna, en el cajón de cada burbuja y en la tool <code>next</code>
        del MCP.
      </p>
    </div>
    <div class="feature">
      <Switch
        checked={!!features.roadmap}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ roadmap: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="map" tint /> Roadmap</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        El calendario como un camino que serpentea: hacia arriba el pasado, hacia abajo el futuro.
        Los módulos e hilos con fecha son casillas con su banda, y cada persona es una pieza parada
        en lo primero que le toca. Sólo lectura. Encendido aparece como «Roadmap» en la columna.
      </p>
    </div>
    <div class="feature">
      <Switch
        checked={!!features.fury}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ fury: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="furious" tint /> Furia de IA</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        La IA se enoja cuando algo importante se rompe: prioridad alta vencida, burbuja inflada,
        olvidada o sin dueño. Encendida, los agentes la ven por MCP con sus razones. Las reglas están
        en Ajustes → Furia, donde se pueden calibrar con datos reales antes de encenderla.
        Experimental.
      </p>
    </div>
    {#each TEAM_FEATURES.filter((f) => f.key === 'code' || f.key === 'artifacts' || f.key === 'inventory' || f.key === 'grillme') as f (f.key)}
      <div class="feature">
        <Switch
          checked={!!features[f.key]}
          disabled={saving || !features.id}
          onCheckedChange={(e: { checked: boolean }) => set({ [f.key]: e.checked })}>
          <Switch.Control><Switch.Thumb /></Switch.Control>
          <Switch.Label><Icon of={f.icon} tint /> {f.label}</Switch.Label>
          <Switch.HiddenInput />
        </Switch>
        <p class="help">{f.help}{f.experimental ? '. Experimental.' : '.'}</p>
      </div>
    {/each}
  </div>
</section>

<style>
  .feature { display: flex; flex-direction: column; gap: 0.4rem; }
  .feature + .feature { margin-top: 1rem; padding-top: 1rem; border-top: 1px solid var(--line); }
  .help { margin: 0; color: var(--faint); font-size: 0.8rem; line-height: 1.45; }
</style>
