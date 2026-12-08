// The GitHub side of the code box (Repos.svelte): the picker's filter and
// the names a repository goes by. Pure, so it is tested without a screen.

/** A repository the project's token can see, as the server lists it. */
export type GitHubRepo = {
  full_name: string;
  name: string;
  html_url: string;
  private: boolean;
  default_branch: string;
  description?: string;
  /** the token's owner may add a webhook to it */
  admin: boolean;
  /** already linked to this project */
  linked: boolean;
};

/** `owner/repo` of a github.com URL, or '' for anything else. */
export function githubName(url: string): string {
  try {
    const u = new URL(url);
    if (!/^(www\.)?github\.com$/i.test(u.host)) return '';
    const parts = u.pathname.replace(/^\/+|\/+$/g, '').replace(/\.git$/, '').split('/');
    return parts.length === 2 && parts[0] && parts[1] ? `${parts[0]}/${parts[1]}` : '';
  } catch {
    return '';
  }
}

/** The picker's list for what was typed: every word must appear in the name
 *  or the description, case aside. Not yet linked first; GitHub's order
 *  (most recently pushed) otherwise. */
export function filterGitHubRepos(list: GitHubRepo[], query: string): GitHubRepo[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const hits = list.filter((r) => {
    const text = `${r.full_name} ${r.description ?? ''}`.toLowerCase();
    return words.every((w) => text.includes(w));
  });
  return [...hits.filter((r) => !r.linked), ...hits.filter((r) => r.linked)];
}
