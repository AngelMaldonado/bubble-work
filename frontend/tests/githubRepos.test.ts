import { expect, test } from 'bun:test';
import { filterGitHubRepos, githubName, type GitHubRepo } from '../src/lib/githubRepos';

const repo = (full_name: string, extra: Partial<GitHubRepo> = {}): GitHubRepo => ({
  full_name,
  name: full_name.split('/')[1],
  html_url: `https://github.com/${full_name}`,
  private: false,
  default_branch: 'main',
  admin: true,
  linked: false,
  ...extra,
});

test('githubName reads owner/repo from a github.com URL only', () => {
  expect(githubName('https://github.com/acme/engine')).toBe('acme/engine');
  expect(githubName('https://github.com/acme/engine.git')).toBe('acme/engine');
  expect(githubName('https://www.github.com/acme/engine/')).toBe('acme/engine');
  expect(githubName('https://gitlab.com/acme/engine')).toBe('');
  expect(githubName('https://github.com/acme')).toBe('');
  expect(githubName('not a url')).toBe('');
});

test('the filter matches every word, in the name or the description', () => {
  const list = [repo('acme/engine', { description: 'The game engine' }), repo('acme/site'), repo('other/docs')];
  expect(filterGitHubRepos(list, '').map((r) => r.full_name)).toEqual(['acme/engine', 'acme/site', 'other/docs']);
  expect(filterGitHubRepos(list, 'ACME').map((r) => r.full_name)).toEqual(['acme/engine', 'acme/site']);
  expect(filterGitHubRepos(list, 'acme game').map((r) => r.full_name)).toEqual(['acme/engine']);
  expect(filterGitHubRepos(list, 'nothing')).toEqual([]);
});

test('what is already linked goes last, the rest keeps GitHub order', () => {
  const list = [repo('a/one', { linked: true }), repo('a/two'), repo('a/three')];
  expect(filterGitHubRepos(list, 'a/').map((r) => r.full_name)).toEqual(['a/two', 'a/three', 'a/one']);
});
