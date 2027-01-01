import { useCallback, useMemo, useRef, type ComponentType } from 'react';
import { toast } from 'sonner';
import { api, type InstructionFindingKind, type InstructionFixKind, type InstructionProposal, type InstructionsReport } from '../../api/client';
import { NO_AGENT, type AgentSessionControl } from '../../components/instructions/agentSession';
import { FileDialog } from '../../components/instructions/FileDialog';
import { InstructionsDetails } from '../../components/instructions/InstructionsDetails';
import { InstructionsTables } from '../../components/instructions/InstructionsTables';
import { activeReport, hasBothTools, shownSelection, type RepoNames } from '../../components/instructions/instructionRows';
import { Headline } from '../../components/instructions/Headline';
import { KindFilter } from '../../components/instructions/KindFilter';
import type { PaneActions } from '../../components/instructions/PassActions';
import { ProposalDialog, type ProposalActionName } from '../../components/instructions/ProposalDialog';
import { Proposals } from '../../components/instructions/Proposals';
import { SetupStrip } from '../../components/instructions/SetupStrip';
import { usePass } from '../../components/instructions/usePass';
import { useProposals } from '../../components/instructions/useProposals';
import { useRefreshOnReturn } from '../../components/instructions/useRefreshOnReturn';
import { TOOLBAR_SECONDARY } from '../../lib/controls';
import { errorMessage } from '../../lib/errorMessage';
import { useFamiliarsParams } from './useFamiliarsParams';
import type { InstructionsState } from './useInstructions';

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
  /** Sticks the pane beside the tables and gives it its width. */
  className: string;
}

const PANE_CLASS = 'sticky top-0 max-h-[100cqh] w-[340px] shrink-0 overflow-y-auto';

const NO_REPOS: RepoNames = [];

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
 */
export function InstructionsTab({
  instructions,
  repos = NO_REPOS,
  Tables = InstructionsTables,
  Pane = InstructionsDetails,
  agent = NO_AGENT,
}: Readonly<{
  instructions: InstructionsState;
  repos?: RepoNames;
  Tables?: ComponentType<InstructionsTablesProps>;
  Pane?: ComponentType<InstructionsPaneProps>;
  /** The agent terminal, which the page holds so that it outlives the tab. */
  agent?: AgentSessionControl;
}>) {
  const { loading, error, reload, refresh } = instructions;
  const { kind, sel, file, ignored, proposal, set } = useFamiliarsParams();
  const report = instructions.data;
  // Findings that concern only the other tool are shown nowhere on the tab.
  const data = useMemo(() => report && activeReport(report), [report]);
  const openFile = useCallback((id: string) => set({ file: id }), [set]);
  const proposals = useProposals();
  const { reload: reloadProposals } = proposals;
  const openProposal = useCallback((id: string | null) => set({ proposal: id }), [set]);
  // The address may have changed while a request was under way.
  const latestOpen = useRef(openProposal);
  latestOpen.current = openProposal;
  // The server reads the files again by itself, but no event says when it has.
  const refreshAfter = useCallback(
    (action: ProposalActionName) => {
      if (action !== 'discard') void refresh();
      reloadProposals();
    },
    [refresh, reloadProposals],
  );
  const passEnded = useCallback(() => {
    void refresh();
    reloadProposals();
  }, [refresh, reloadProposals]);
  const passes = usePass(passEnded);
  const watchEditor = useRefreshOnReturn(refresh);
  const fix = useCallback(
    async (findingId: string, fixKind: InstructionFixKind) => {
      const { proposalId } = await api.fixInstructionFinding(findingId, fixKind);
      reloadProposals();
      latestOpen.current(proposalId);
    },
    [reloadProposals],
  );
  const { start } = passes;
  const runAgain = useCallback(
    ({ pass, fileId, findingId }: InstructionProposal) => {
      openProposal(null);
      const again = pass === 'remove' || pass === 'migrate' ? fix(findingId, pass) : start(fileId);
      again.catch((err: unknown) => toast.error(errorMessage(err)));
    },
    [openProposal, fix, start],
  );

  if (!data) return <NoReport loading={loading} error={error} onRetry={reload} />;
  const selected = shownSelection(data, repos, kind, sel, ignored);
  const toggleIgnored = () => set({ ignored: !ignored });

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
        <div className="flex items-start gap-3">
          <div className="min-w-0 flex-1">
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
            <Proposals report={data} repos={repos} proposals={proposals} passes={passes} onOpen={openProposal} />
          </div>
          <Pane
            report={data}
            repos={repos}
            selected={selected}
            onOpenFile={openFile}
            ignoredOpen={ignored}
            onToggleIgnored={toggleIgnored}
            actions={{ pass: passes, fix, agent }}
            className={PANE_CLASS}
          />
        </div>
      </div>
      <SetupStrip checkedAt={data.checkedAt} onInstalled={reload} />
      <FileDialog files={data.files} fileId={file} onClose={() => set({ file: null })} onEdit={watchEditor} />
      <ProposalDialog
        proposalId={proposal}
        findings={data.findings}
        repos={repos}
        onClose={() => openProposal(null)}
        onChanged={refreshAfter}
        onRunAgain={runAgain}
      />
    </div>
  );
}
