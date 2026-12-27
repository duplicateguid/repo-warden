/** Rows with three levels of lineage, for the tests of the trees. */
import type { Familiar, WorktreeState } from '../../api/client';

interface Spec {
  id: string;
  state: WorktreeState;
  repo?: string;
  /** The worktree's directory, under the repository unless it starts with `/`. */
  dir?: string;
  branch?: string;
  parent?: string;
  parentName?: string;
  /** Without one the row is a worktree with no session. */
  session?: string;
}

export function familiar({ id, state, repo = 'app', dir = id, branch = dir, parent, parentName, session }: Spec): Familiar {
  const path = dir.startsWith('/') ? dir : `/srv/demo/${repo}/.claude/worktrees/${dir}`;
  return {
    id,
    state,
    origin: 'claude-desktop',
    repoId: repo,
    repoName: repo,
    parent,
    parentName,
    session: session
      ? { id, name: session, cwd: path, status: 'idle', statusSince: '2026-01-12T07:00:00Z', startedAt: '2026-01-12T07:00:00Z', origin: 'claude-desktop' }
      : undefined,
    worktree: {
      path,
      branch,
      head: 'a1b2c3d',
      isMain: false,
      isBare: false,
      detached: false,
      locked: false,
      prunable: false,
      merged: false,
      status: 'clean',
      uncommittedChanges: 0,
      ahead: 0,
      behind: 0,
      remoteGone: false,
    },
  };
}

/** A session that started a coordinator, which has two subagents and a session in another repository. */
export const root = familiar({ id: 'root', state: 'resting', session: 'Plan the work', dir: '/srv/demo/app', branch: 'main' });
export const coordinator = familiar({ id: 'coord', state: 'resting', session: 'Coordinate', parent: 'root' });
export const firstAgent = familiar({ id: 'app:a1', state: 'parked', dir: 'agent-a1111111111', branch: 'block/one', parent: 'coord' });
export const otherRepo = familiar({ id: 'other', state: 'needs-you', repo: 'dots', session: 'Check export', parent: 'coord' });
/** A second parent, one of whose children is at risk. */
export const second = familiar({ id: 'second', state: 'active', session: 'Release notes', dir: '/srv/demo/app', branch: 'release' });
export const secondChild = familiar({ id: 'app:a2', state: 'at-risk', dir: 'agent-a2222222222', branch: 'block/two', parent: 'second' });
export const loner = familiar({ id: 'loner', state: 'active', session: 'Alone' });
export const orphan = familiar({ id: 'app:a3', state: 'landed', dir: 'agent-a3333333333', branch: 'block/three', parentName: 'An ended session' });

/** In the server's order: most urgent first. */
export const LINEAGE_ROWS = [otherRepo, second, loner, root, coordinator, secondChild, firstAgent, orphan];
