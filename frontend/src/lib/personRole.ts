// A person's role in the department, as Settings → People shows it: member,
// team lead or global lead. Team lead is not a field of the person: it is
// leading at least one shared team by their own row (the server's
// `PersonRoleOf`, internal/bubble/person_role.go). Personal teams never count.
import type { Team } from './api';

export type DeptRole = 'member' | 'team_lead' | 'lead';

/** The shared teams each person leads by their own row, `user` → team ids,
 *  from the teams list (`/api/teams`, members included). */
export function ledTeamsByPerson(teams: readonly Pick<Team, 'id' | 'personal' | 'members'>[]): Record<string, string[]> {
  const out: Record<string, string[]> = {};
  for (const team of teams) {
    if (team.personal) continue;
    for (const m of team.members ?? []) {
      if (m.role === 'lead') (out[m.user] ??= []).push(team.id);
    }
  }
  return out;
}

/** The role shown for a person: global lead by their own role; otherwise team
 *  lead if they lead a shared team; otherwise member. */
export function deptRole(person: { id: string; role?: string }, led: Record<string, string[]>): DeptRole {
  if (person.role === 'lead') return 'lead';
  return (led[person.id] ?? []).length ? 'team_lead' : 'member';
}
