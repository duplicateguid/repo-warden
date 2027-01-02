import { useCallback, useMemo, type ComponentType } from 'react';
import type { InstructionFindingKind, InstructionsReport, Job } from '../../api/client';
import { NO_AGENT, type AgentSessionControl } from '../../components/instructions/agentSession';
import { lastEndedSessions } from '../../components/instructions/endedSessions';
import { FileDialog } from '../../components/instructions/FileDialog';
import { InstructionsDetails } from '../../components/instructions/InstructionsDetails';
import { InstructionsTables } from '../../components/instructions/InstructionsTables';
import { activeReport, hasBothTools, shownSelection, type RepoNames } from '../../components/instructions/instructionRows';
import { Headline } from '../../components/instructions/Headline';
import { KindFilter } from '../../components/instructions/KindFilter';
import type { PaneActions } from '../../components/instructions/PassActions';
import { ProposalDialog } from '../../components/instructions/ProposalDialog';
import { ProposalHistory } from '../../components/instructions/ProposalHistory';
import { Proposals } from '../../components/instructions/Proposals';
import { SetupStrip } from '../../components/instructions/SetupStrip';
import { useRefreshOnReturn } from '../../components/instructions/useRefreshOnReturn';
import { TOOLBAR_SECONDARY } from '../../lib/controls';
import { PANE, TABLE_AND_PANE, TABLE_COLUMN } from './paneLayout';
import { useFamiliarsParams } from './useFamiliarsParams';
import type { InstructionsState } from './useInstructions';
import { useProposalFlow } from './useProposalFlow';

const LOADING_TEXT = 'Reading instruction files…';
const MUTED_TEXT = 'px-4 py-3 text-sm text-[var(--arc-text-secondary)]';

/** What the tables beside the pane are drawn from. */
export interface InstructionsTablesProps {
  report: InstructionsReport;
  /** Names the repositories of the report. */
  repos: RepoNames;
  /** Only findings of this kind, and the rows that have them; null shows all. */
  kind: InstructionFindingKind | null;
  /** The selected row: a file id or a repository id. */
  selected: string | null;
  onSelect: (id: string | null) => void;
  /** Opens a file, by its id. */
  onOpenFile: (id: string) => void;
  /** Whether the files the active agent ignores are listed. */
  ignoredOpen: boolean;
  onToggleIgnored: () => void;
}

/** What the pane beside the tables is drawn from. */
export interface InstructionsPaneProps {
  report: InstructionsReport;
  repos: RepoNames;
  selected: string | null;
  onOpenFile: (id: string) => void;
  ignoredOpen: boolean;
  onToggleIgnored: () => void;
  /** The running pass, and what the pane's controls do. */
  actions: PaneActions;
  /** Places the pane beside or below the tables and gives it its width. */
  className: string;
}

const PANE_CLASS = `${PANE} w-[340px]`;

const NO_REPOS: RepoNames = [];
const NO_JOBS: ReadonlyArray<Job> = [];

/** Before there is a report: still reading, or why it failed. */
function NoReport({ loading, error, onRetry }: Readonly<{ loading: boolean; error: string; onRetry: () => void }>) {
  if (loading) return <p className={MUTED_TEXT}>{LOADING_TEXT}</p>;
  return (
    <div role="alert" className="flex items-center gap-3 px-4 py-3 text-sm text-[var(--arc-text-primary)]">
      <span>{error}</span>
      <button type="button" onClick={onRetry} className={TOOLBAR_SECONDARY}>
        Retry
      </button>
    </div>
  );
}

/**
 * The Familiars page's instruction files: the filter by finding over the tables
 * and the details pane, which `Tables` and `Pane` replace. The filter, the
 * selected row, the open file and the open proposal are the URL's (see `familiarsLink`); while the
 * URL names no row the tables show, the one with the most findings is selected.
 * Opening a file or a proposal adds to the history, so that Back closes it.
 */
export function InstructionsTab({
  instructions,
  repos = NO_REPOS,
  Tables = InstructionsTables,
  Pane = InstructionsDetails,
  agent = NO_AGENT,
  jobs = NO_JOBS,
}: Readonly<{
  instructions: InstructionsState;
  repos?: RepoNames;
  Tables?: ComponentType<InstructionsTablesProps>;
  Pane?: ComponentType<InstructionsPaneProps>;
  /** The agent terminal, which the page holds so that it outlives the tab. */
  agent?: AgentSessionControl;
  /** The jobs, among them the agent sessions that have ended. */
  jobs?: ReadonlyArray<Job>;
}>) {
  const { loading, error, reload, refresh } = instructions;
  const params = useFamiliarsParams();
  const { kind, sel, file, ignored, proposal, set, openDialog, closeDialog } = params;
  const report = instructions.data;
  // Findings that concern only the other tool are shown nowhere on the tab.
  const data = useMemo(() => report && activeReport(report), [report]);
  const endedSessions = useMemo(() => lastEndedSessions(jobs), [jobs]);
  const openFile = useCallback((id: string) => openDialog({ file: id }), [openDialog]);
  const flow = useProposalFlow(data, repos, params, refresh, agent.session);
  const { proposals, passes, agentRepoIds } = flow;
  const watchEditor = useRefreshOnReturn(refresh);

  if (!data) return <NoReport loading={loading} error={error} onRetry={reload} />;
  const selected = shownSelection(data, repos, kind, sel, ignored);
  const toggleIgnored = () => set({ ignored: !ignored });
  const actions = { pass: passes, fix: flow.fix, agent, agentRepoIds, endedSessions };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-col gap-2 border-b border-[var(--arc-border)] px-4 py-2">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <KindFilter findings={data.findings} selected={kind} onSelect={(next) => set({ kind: next })} />
          <Headline
            tokens={data.alwaysLoadedTokens[data.activeTool].toLocaleString('en-US')}
            tool={data.activeTool}
            budget={data.weightBudgetTokens}
            configured={hasBothTools(data)}
          />
        </div>
        {error && (
          <p role="alert" className="text-xs text-[var(--arc-text-primary)]">
            {error}
          </p>
        )}
      </div>
      {/* A size container, so that the pane is never taller than the room it sticks in. */}
      <div className="flex-1 overflow-y-auto px-4 py-3 [container-type:size]">
        <div className={TABLE_AND_PANE}>
          <div className={TABLE_COLUMN}>
            <Proposals
              report={data}
              repos={repos}
              proposals={proposals}
              passes={passes}
              agentRepoIds={agentRepoIds}
              onOpen={flow.open}
            />
            <Tables
              report={data}
              repos={repos}
              kind={kind}
              selected={selected}
              onSelect={(id) => set({ sel: id })}
              onOpenFile={openFile}
              ignoredOpen={ignored}
              onToggleIgnored={toggleIgnored}
            />
            <ProposalHistory
              repos={repos}
              proposals={proposals.proposals}
              undoLost={proposals.undoLost}
              agentRepoIds={agentRepoIds}
              onOpen={flow.open}
              onUndo={flow.undo}
            />
          </div>
          <Pane
            report={data}
            repos={repos}
            selected={selected}
            onOpenFile={openFile}
            ignoredOpen={ignored}
            onToggleIgnored={toggleIgnored}
            actions={actions}
            className={PANE_CLASS}
          />
        </div>
      </div>
      <SetupStrip checkedAt={data.checkedAt} activeTool={data.activeTool} onInstalled={reload} />
      <FileDialog files={data.files} fileId={file} onClose={closeDialog} onEdit={watchEditor} shorten={{ report: data, actions }} />
      <ProposalDialog
        proposalId={proposal}
        findings={data.findings}
        repos={repos}
        agentRepoIds={agentRepoIds}
        onClose={flow.close}
        onChanged={flow.changed}
        onDone={flow.done}
        onRunAgain={flow.runAgain}
      />
    </div>
  );
}
