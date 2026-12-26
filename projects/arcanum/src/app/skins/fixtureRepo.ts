import type { Repository } from '../components/RepoCard';

/** A repository to render skin presenters with in tests. */
export const FIXTURE_REPO: Repository = {
  id: 'fixture',
  name: 'fixture-repo',
  path: '/src/fixture-repo',
  branch: 'main',
  status: 'clean',
  lastCommit: 'feat: fixture',
  lastPull: 'now',
  ahead: 0,
  behind: 0,
  uncommittedChanges: 0,
  isGitHub: false,
  hasGolem: false,
  remoteUrl: 'git@github.com:you/fixture-repo.git',
  remoteProtocol: 'ssh',
};
