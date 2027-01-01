import { useMemo } from 'react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { FamiliarsResponse, Repository } from '../api/client';
import type { FamiliarsTab } from '../components/familiar/familiarsLink';
import { useTopbar } from '../shell/ShellContext';
import { useAgentSession } from '../components/instructions/agentSession';
import { AgentTerminal } from '../components/instructions/AgentTerminal';
import { activeReport } from '../components/instructions/instructionRows';
import { NO_COUNT } from '../components/instructions/kindFilterOptions';
import { FamiliarsTabList } from './familiars/FamiliarsTabList';
import { InstructionsRefresh } from './familiars/InstructionsRefresh';
import { InstructionsTab } from './familiars/InstructionsTab';
import { noToolHome } from './familiars/instructionsSummary';
import { NoToolHome } from './familiars/NoToolHome';
import { SessionsTab } from './familiars/SessionsTab';
import { useFamiliarsParams } from './familiars/useFamiliarsParams';
import { useInstructions } from './familiars/useInstructions';
import type { FamiliarsState } from './useFamiliars';

const sessionCount = (count: number) => `${count} agent ${count === 1 ? 'session' : 'sessions'}`;

const PANEL_CLASS = 'min-h-0';

/** How many rows have an agent session, in a tracked repository or not. */
const countSessions = ({ rows, unattached }: FamiliarsResponse) =>
  [...rows, ...unattached].filter((row) => row.session).length;

/**
 * Familiars destination: the page's heading and its tabs. The open tab is the
 * URL's, and only that one is mounted: the other keeps its filters in the URL.
 * The agent terminal is held here, so that changing tabs does not end it.
 * `repos` names the repositories of both tabs. With neither tool set up on
 * this machine, both tabs show that instead.
 */
export function FamiliarsView({ familiars, repos }: Readonly<{
  familiars: FamiliarsState;
  repos?: ReadonlyArray<Pick<Repository, 'id' | 'name'>>;
}>) {
  const { data } = familiars;
  const { tab, set } = useFamiliarsParams();
  const sessions = data ? countSessions(data) : undefined;
  const instructions = useInstructions();
  const report = instructions.data;
  const unavailable = noToolHome(report);
  const agent = useAgentSession(instructions.refresh);

  useTopbar(
    useMemo(
      () => ({
        subtitle: sessions === undefined || unavailable ? undefined : sessionCount(sessions),
        // The search is over the sessions.
        showSearch: tab === 'sessions' && !unavailable,
        searchPlaceholder: 'Filter familiars…',
      }),
      [sessions, tab, unavailable],
    ),
  );

  const greyed = report && unavailable && <NoToolHome report={report} onInstalled={instructions.reload} />;
  const refreshShown = report && (tab === 'instructions' || unavailable);

  return (
    <Tabs value={tab} onValueChange={(next) => set({ tab: next as FamiliarsTab })} className="h-full min-h-0 gap-0">
      <FamiliarsTabList
        counts={unavailable ? { sessions: NO_COUNT, instructions: NO_COUNT } : { sessions, instructions: report ? activeReport(report).findings.length : undefined }}
        disabled={unavailable}
      >
        {refreshShown && (
          <InstructionsRefresh
            // With nothing found, a time would say nothing.
            at={unavailable ? undefined : report.checkedAt}
            busy={instructions.refreshing}
            onRefresh={() => void instructions.refresh()}
          />
        )}
      </FamiliarsTabList>
      <TabsContent value="sessions" className={PANEL_CLASS}>
        {greyed || <SessionsTab familiars={familiars} repos={repos} />}
      </TabsContent>
      <TabsContent value="instructions" className={PANEL_CLASS}>
        {greyed || <InstructionsTab instructions={instructions} repos={repos} agent={agent} />}
      </TabsContent>
      <AgentTerminal agent={agent} repos={repos} away={tab !== 'instructions'} />
    </Tabs>
  );
}
