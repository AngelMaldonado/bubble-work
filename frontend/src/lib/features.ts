// Las funciones que se ven: las del departamento (`features`), matizadas por lo
// que decide cada equipo (`team_features`). El valor de un equipo, si lo dice;
// si no, el del departamento. Mi espacio no es de un equipo: siempre global.
import type { Features, Team, TeamFeatureKey } from './api';

/** Per-team switches. `experimental` ones are labelled so and start off on a
 *  new instance. Core features have no switch. */
export const TEAM_FEATURES: { key: TeamFeatureKey; label: string; icon: string; experimental?: boolean; help: string }[] = [
  { key: 'sequence', label: 'Secuencia', icon: 'compass', help: 'el orden de ejecución del equipo' },
  { key: 'roadmap', label: 'Roadmap', icon: 'map', help: 'el calendario como un camino' },
  { key: 'code', label: 'Código', icon: 'tools', help: 'repositorios enlazados, GitHub y BW-n' },
  { key: 'artifacts', label: 'Artefactos', icon: 'question', help: 'interrogatorios y markdown efímero de los agentes' },
  { key: 'inventory', label: 'Inventario', icon: 'key', help: 'servidores, dominios y servicios' },
  { key: 'fury', label: 'Furia de IA', icon: 'furious', experimental: true, help: 'lo importante que se está rompiendo' },
  { key: 'grillme', label: 'Grill Me', icon: 'search', experimental: true, help: 'planear con una IA en el servidor' },
];

/** ¿Encendida para este equipo? Sin equipo, la del departamento. */
export function teamFeatureOn(global: Features, team: Pick<Team, 'features'> | undefined, key: TeamFeatureKey): boolean {
  const v = team?.features?.[key];
  if (v === 'on') return true;
  if (v === 'off') return false;
  return !!global[key];
}

/** Los ids de los equipos que tienen una función encendida. */
export function teamsWith(global: Features, teams: (Pick<Team, 'features'> & { id: string })[], key: TeamFeatureKey): string[] {
  return teams.filter((t) => teamFeatureOn(global, t, key)).map((t) => t.id);
}

/** Las funciones como las ve quien mira: las del equipo actual o, en «Todos
 *  los equipos», encendida si algún equipo de la vista la tiene. */
export function effectiveFeatures(global: Features, teams: Pick<Team, 'features'>[]): Features {
  const out: Features = { ...global };
  for (const { key } of TEAM_FEATURES) {
    out[key] = teams.length ? teams.some((t) => teamFeatureOn(global, t, key)) : !!global[key];
  }
  return out;
}
