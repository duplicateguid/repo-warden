import { useMemo } from 'react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import type { FamiliarsResponse, Repository } from '../api/client';
import { FAMILIARS_TABS, type FamiliarsTab } from '../components/familiar/familiarsLink';
import { useTopbar } from '../shell/ShellContext';
import { useAgentSession } from '../components/instructions/agentSession';
import { AgentTerminal } from '../components/instructions/AgentTerminal';
import { activeReport } from '../components/instructions/instructionRows';
import { NO_COUNT } from '../components/instructions/kindFilterOptions';
import { FamiliarsTabList } from './familiars/FamiliarsTabList';
import { InstructionsRefresh } from './familiars/InstructionsRefresh';
import { InstructionsTab } from './familiars/InstructionsTab';
import { JobsTab } from './familiars/JobsTab';
import { isUnfinished } from '../components/jobs/jobModel';
import { useJobs } from '../components/jobs/jobStore';
import { noToolHome } from './familiars/instructionsSummary';
import { NoToolHome } from './familiars/NoToolHome';
import { SessionsTab } from './familiars/SessionsTab';
import { useFamiliarsParams } from './familiars/useFamiliarsParams';
import { useInstructions } from './familiars/useInstructions';
import type { FamiliarsState } from './useFamiliars';

const sessionCount = (count: number) => `${count} agent ${count === 1 ? 'session' : 'sessions'}`;

const PANEL_CLASS = 'min-h-0';
/** The tabs about the tools' own files and sessions, which need one of them set up. */
const TOOL_TABS: ReadonlyArray<FamiliarsTab> = ['sessions', 'instructions'];
const TABS_WITHOUT_JOBS = FAMILIARS_TABS.filter((tab) => tab !== 'jobs');

/** How many rows have an agent session, in a tracked repository or not. */
const countSessions = ({ rows, unattached }: FamiliarsResponse) =>
  [...rows, ...unattached].filter((row) => row.session).length;

/**
 * Familiars destination: the page's heading and its tabs. The open tab is the
 * URL's, and only that one is mounted: the others keep their filters in the URL.
 * The agent terminal is held here, so that changing tabs does not end it.
 * `repos` names the repositories of the tabs. With neither tool set up on this
 * machine, the Sessions and Instructions tabs show that instead. The Jobs tab is
 * there only with the job runtime.
 */
export function FamiliarsView({ familiars, repos }: Readonly<{
  familiars: FamiliarsState;
  repos?: ReadonlyArray<Pick<Repository, 'id' | 'name'>>;
}>) {
  const { data } = familiars;
  const { tab: urlTab, set } = useFamiliarsParams();
  const { jobs, runtime } = useJobs();
  const hasJobs = runtime?.present === true;
  // Until the runtime is known, a link to the Jobs tab waits for it.
  const tab = urlTab === 'jobs' && runtime && !hasJobs ? 'sessions' : urlTab;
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
  const refreshShown = report && (tab === 'instructions' || (unavailable && tab !== 'jobs'));

  return (
    <Tabs value={tab} onValueChange={(next) => set({ tab: next as FamiliarsTab })} className="h-full min-h-0 gap-0">
      <FamiliarsTabList
        tabs={hasJobs ? FAMILIARS_TABS : TABS_WITHOUT_JOBS}
        counts={{
          ...(unavailable ? { sessions: NO_COUNT, instructions: NO_COUNT } : { sessions, instructions: report ? activeReport(report).findings.length : undefined }),
          jobs: jobs.filter(isUnfinished).length,
        }}
        disabled={unavailable ? TOOL_TABS : undefined}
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
      <TabsContent value="jobs" className={PANEL_CLASS}>
        {hasJobs && <JobsTab repos={repos} />}
      </TabsContent>
      <TabsContent value="instructions" className={PANEL_CLASS}>
        {greyed || <InstructionsTab instructions={instructions} repos={repos} agent={agent} />}
      </TabsContent>
      <AgentTerminal agent={agent} repos={repos} away={tab !== 'instructions'} />
    </Tabs>
  );
}
