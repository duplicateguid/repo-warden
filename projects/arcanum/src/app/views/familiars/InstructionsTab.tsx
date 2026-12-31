import { useCallback, type ComponentType } from 'react';
import type { InstructionFindingKind, InstructionsReport } from '../../api/client';
import { FileDialog } from '../../components/instructions/FileDialog';
import { InstructionsDetails } from '../../components/instructions/InstructionsDetails';
import { InstructionsTables } from '../../components/instructions/InstructionsTables';
import { shownSelection, type RepoNames } from '../../components/instructions/instructionRows';
import { Headline } from '../../components/instructions/Headline';
import { KindFilter } from '../../components/instructions/KindFilter';
import { SetupStrip } from '../../components/instructions/SetupStrip';
import { TOOLBAR_SECONDARY } from '../../lib/controls';
import { headlineTool } from './instructionsSummary';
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
}

/** What the pane beside the tables is drawn from. */
export interface InstructionsPaneProps {
  report: InstructionsReport;
  repos: RepoNames;
  selected: string | null;
  onOpenFile: (id: string) => void;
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
 * selected row and the open file are the URL's (see `familiarsLink`); while the
 * URL names no row the tables show, the one with the most findings is selected.
 */
export function InstructionsTab({
  instructions,
  repos = NO_REPOS,
  Tables = InstructionsTables,
  Pane = InstructionsDetails,
}: Readonly<{
  instructions: InstructionsState;
  repos?: RepoNames;
  Tables?: ComponentType<InstructionsTablesProps>;
  Pane?: ComponentType<InstructionsPaneProps>;
}>) {
  const { data, loading, error, reload } = instructions;
  const { kind, sel, file, set } = useFamiliarsParams();
  const openFile = useCallback((id: string) => set({ file: id }), [set]);

  if (!data) return <NoReport loading={loading} error={error} onRetry={reload} />;
  const selected = shownSelection(data, repos, kind, sel);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-col gap-2 border-b border-[var(--arc-border)] px-4 py-2">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <KindFilter findings={data.findings} selected={kind} onSelect={(next) => set({ kind: next })} />
          <Headline
            tokens={data.alwaysLoadedTokens[headlineTool(data)].toLocaleString('en-US')}
            tool={headlineTool(data)}
            budget={data.weightBudgetTokens}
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
            />
          </div>
          <Pane report={data} repos={repos} selected={selected} onOpenFile={openFile} className={PANE_CLASS} />
        </div>
      </div>
      <SetupStrip checkedAt={data.checkedAt} />
      <FileDialog files={data.files} fileId={file} onClose={() => set({ file: null })} />
    </div>
  );
}
