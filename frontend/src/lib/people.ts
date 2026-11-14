import { t } from './i18n';

/** The email may not be visible and the name is optional. We never use the id
 * as a name, nor ask for more permissions to get a fallback. */
export function named(
  person: { display_name?: string | null; email?: string | null; deleted_at?: string | null } | null | undefined,
  fallback = t('no name'),
): string {
  const name = person?.display_name?.trim() || person?.email?.trim() || fallback;
  return person?.deleted_at ? t('{name} (deleted)', { name }) : name;
}

/** Normalises before filtering: Zag needs a valid itemToString too.
 * Keeps the identity and any extra data, without mutating the response. */
export function matchingPeople<T extends { id: string; name?: string | null }>(
  people: readonly T[],
  query: string,
): (T & { name: string })[] {
  const needle = query.trim().toLowerCase();
  return people
    .map((person) => ({ ...person, name: named({ display_name: person.name }) }))
    .filter((person) => person.name.toLowerCase().includes(needle));
}
