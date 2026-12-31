import { useMemo } from 'react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { FamiliarsResponse, Repository } from '../api/client';
import type { FamiliarsTab } from '../components/familiar/familiarsLink';
import { useTopbar } from '../shell/ShellContext';
import { FamiliarsTabList } from './familiars/FamiliarsTabList';
import { InstructionsTab } from './familiars/InstructionsTab';
import { SessionsTab } from './familiars/SessionsTab';
import { useFamiliarsParams } from './familiars/useFamiliarsParams';
import type { FamiliarsState } from './useFamiliars';

const sessionCount = (count: number) => `${count} agent ${count === 1 ? 'session' : 'sessions'}`;

const PANEL_CLASS = 'min-h-0';

/** How many rows have an agent session, in a tracked repository or not. */
const countSessions = ({ rows, unattached }: FamiliarsResponse) =>
  [...rows, ...unattached].filter((row) => row.session).length;

/**
 * Familiars destination: the page's heading and its tabs. The open tab is the
 * URL's, and only that one is mounted: the other keeps its filters in the URL.
 * `repos` names the repository of the `repo` filter.
 */
export function FamiliarsView({ familiars, repos }: Readonly<{
  familiars: FamiliarsState;
  repos?: ReadonlyArray<Pick<Repository, 'id' | 'name'>>;
}>) {
  const { data } = familiars;
  const { tab, set } = useFamiliarsParams();
  const sessions = data ? countSessions(data) : undefined;

  useTopbar(
    useMemo(
      () => ({
        subtitle: sessions === undefined ? undefined : sessionCount(sessions),
        // The search is over the sessions.
        showSearch: tab === 'sessions',
        searchPlaceholder: 'Filter familiars…',
      }),
      [sessions, tab],
    ),
  );

  return (
    <Tabs value={tab} onValueChange={(next) => set({ tab: next as FamiliarsTab })} className="h-full min-h-0 gap-0">
      <FamiliarsTabList counts={{ sessions }} />
      <TabsContent value="sessions" className={PANEL_CLASS}>
        <SessionsTab familiars={familiars} repos={repos} />
      </TabsContent>
      <TabsContent value="instructions" className={PANEL_CLASS}>
        <InstructionsTab />
      </TabsContent>
    </Tabs>
  );
}
