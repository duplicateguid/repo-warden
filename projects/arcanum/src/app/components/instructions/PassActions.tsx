/**
 * What the details pane offers to do about a file or a finding. Each control
 * opens the diff of a change, or starts the one pass that drafts one: nothing is
 * written here.
 */
import { useState } from 'react';
import type { InstructionFile, InstructionFinding, InstructionFixKind, InstructionsReport } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { errorMessage } from '../../lib/errorMessage';
import { atWorkReason } from './agentAtWork';
import type { AgentSessionControl } from './agentSession';
import type { EndedSessions } from './endedSessions';
import { Visible } from './hiddenText';
import { FIX_LABELS } from './proposalText';
import type { PassState } from './usePass';

export const TIGHTEN_LABEL = 'Shorten with an agent';
export const PASS_RUNNING_REASON = 'Another pass is running.';
export const PARTIAL_REASON = 'This repository was not looked through in full, so no fix is offered.';

/** What the pane's controls act through. */
export interface PaneActions {
  pass: PassState;
  /** Previews the fix of a finding, in the dialog; rejects with the reason. */
  fix: (findingId: string, kind: InstructionFixKind) => Promise<void>;
  /** The agent terminal docked under the tab. */
  agent: AgentSessionControl;
  /** The repositories that an agent session works in, where nothing else is done. */
  agentRepoIds: ReadonlyArray<string>;
  /** The agent session that ended last in each repository, by the repository's id. */
  endedSessions: EndedSessions;
}

/** The server has the same number in internal/server/instructions_passes.go. */
const SHORTEN_OVER_TOKENS = 500;

/** Whether the file is long enough to be shortened, or a weight finding names it. */
export const offersShorten = (report: InstructionsReport, { id, tokens }: InstructionFile) =>
  tokens > SHORTEN_OVER_TOKENS || report.findings.some(({ kind, fileId }) => kind === 'weight' && fileId === id);

const BUTTON = accentAction('purple', 'sm');

/** One request at a time from a control, and why the last one failed. */
function useRequest() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const run = (request: () => Promise<void>) => {
    setBusy(true);
    setError('');
    request()
      .catch((err: unknown) => setError(errorMessage(err)))
      .finally(() => setBusy(false));
  };
  return { busy, error, run };
}

function Refusal({ text, className = '' }: Readonly<{ text: string; className?: string }>) {
  if (!text) return null;
  return (
    <p role="alert" className={`mt-1 break-words text-[var(--arc-text-primary)] ${className}`}>
      <Visible text={text} />
    </p>
  );
}

export function TightenButton({ fileId, pass, blocked = '', inline = false }: Readonly<{
  fileId: string;
  pass: PassState;
  /** Why the file cannot be worked on now, or nothing. */
  blocked?: string;
  /** Beside other things in a row that wraps, with a refusal on a line under them all. */
  inline?: boolean;
}>) {
  const { busy, error, run } = useRequest();
  const reason = blocked || (pass.running ? PASS_RUNNING_REASON : '');
  return (
    <div className={inline ? 'contents' : 'mt-1'}>
      <button
        type="button"
        className={BUTTON}
        disabled={busy || reason !== ''}
        title={reason || undefined}
        onClick={() => run(() => pass.start(fileId))}
      >
        {TIGHTEN_LABEL}
      </button>
      <Refusal text={error} className={inline ? 'order-last basis-full' : ''} />
    </div>
  );
}

/** The same for a file, wherever it is shown, if it is long enough. */
export function ShortenFile({ report, file, actions, inline }: Readonly<{
  report: InstructionsReport;
  file: InstructionFile;
  actions: PaneActions;
  inline?: boolean;
}>) {
  if (!offersShorten(report, file)) return null;
  return <TightenButton key={file.id} fileId={file.id} pass={actions.pass} blocked={atWorkReason(actions.agentRepoIds, file)} inline={inline} />;
}

/** The two fixes. Each opens the diff of what it would do. */
function FixButtons({ findingId, blocked, fix }: Readonly<{ findingId: string; blocked: string; fix: PaneActions['fix'] }>) {
  const { busy, error, run } = useRequest();
  return (
    <div className="mt-1">
      <div className="flex flex-wrap items-center gap-1.5">
        {(Object.keys(FIX_LABELS) as InstructionFixKind[]).map((kind) => (
          <button
            key={kind}
            type="button"
            className={BUTTON}
            disabled={blocked !== '' || busy}
            title={blocked || undefined}
            onClick={() => run(() => fix(findingId, kind))}
          >
            {FIX_LABELS[kind]}
          </button>
        ))}
      </div>
      <Refusal text={error} />
    </div>
  );
}

/**
 * The control of a finding, if it has one: a pass for a weight finding of a
 * file, and the fixes with no agent for wrong tool and drift.
 */
export function FindingAction({
  finding,
  report,
  actions,
}: Readonly<{ finding: InstructionFinding; report: InstructionsReport; actions: PaneActions }>) {
  switch (finding.kind) {
    case 'weight':
      return finding.fileId ? (
        <TightenButton
          fileId={finding.fileId}
          pass={actions.pass}
          blocked={atWorkReason(actions.agentRepoIds, report.files.find(({ id }) => id === finding.fileId) ?? finding)}
        />
      ) : null;
    case 'wrong_tool':
    case 'drift': {
      const partial = report.repos.some((repo) => repo.repoId === finding.repoId && repo.partial);
      const blocked = atWorkReason(actions.agentRepoIds, finding) || (partial ? PARTIAL_REASON : '');
      return <FixButtons findingId={finding.id} blocked={blocked} fix={actions.fix} />;
    }
    case 'missing':
    case 'broken':
    case 'risk':
      // Drafting is the agent section's (AgentSection); the others have no fix.
      return null;
  }
}
