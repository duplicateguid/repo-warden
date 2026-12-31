import { useMemo } from 'react';
import type { FamiliarsResponse, Repository } from '../api/client';
import { useTopbar } from '../shell/ShellContext';
import { SessionsTab } from './familiars/SessionsTab';
import type { FamiliarsState } from './useFamiliars';

const sessionCount = (count: number) => `${count} agent ${count === 1 ? 'session' : 'sessions'}`;

/** How many rows have an agent session, in a tracked repository or not. */
const countSessions = ({ rows, unattached }: FamiliarsResponse) =>
  [...rows, ...unattached].filter((row) => row.session).length;

/**
 * Familiars destination: the page's heading, over its sessions.
 * `repos` names the repository of the `repo` filter.
 */
export function FamiliarsView({ familiars, repos }: Readonly<{
  familiars: FamiliarsState;
  repos?: ReadonlyArray<Pick<Repository, 'id' | 'name'>>;
}>) {
  const { data } = familiars;
  const sessions = data ? countSessions(data) : undefined;

  useTopbar(
    useMemo(
      () => ({
        subtitle: sessions === undefined ? undefined : sessionCount(sessions),
        showSearch: true,
        searchPlaceholder: 'Filter familiars…',
      }),
      [sessions],
    ),
  );

  return <SessionsTab familiars={familiars} repos={repos} />;
}
