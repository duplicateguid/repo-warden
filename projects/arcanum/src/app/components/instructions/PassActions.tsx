/**
 * What the details pane offers to do about a file or a finding. Each control
 * makes a proposal, or starts the one pass that does: nothing is written here.
 */
import { useState } from 'react';
import type { InstructionFinding, InstructionFixKind, InstructionsReport } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { errorMessage } from '../../lib/errorMessage';
import type { AgentSessionControl } from './agentSession';
import { Visible } from './hiddenText';
import type { PassState } from './usePass';

export const TIGHTEN_LABEL = 'Tighten with agent';
export const PROPOSE_LABEL = 'Propose…';
export const FIX_LABEL = 'Fix…';
export const FIX_LABELS: Record<InstructionFixKind, string> = { remove: 'Remove', migrate: 'Migrate' };
export const PASS_RUNNING_REASON = 'Another pass is running.';
export const PARTIAL_REASON = 'This repository was not looked through in full, so no fix is offered.';

/** What the pane's controls act through. */
export interface PaneActions {
  pass: PassState;
  /** Makes the proposal that fixes a finding and opens it; rejects with the reason. */
  fix: (findingId: string, kind: InstructionFixKind) => Promise<void>;
  /** The agent terminal docked under the tab. */
  agent: AgentSessionControl;
}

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

function Refusal({ text }: Readonly<{ text: string }>) {
  if (!text) return null;
  return (
    <p role="alert" className="mt-1 break-words text-[var(--arc-text-primary)]">
      <Visible text={text} />
    </p>
  );
}

export function TightenButton({ fileId, pass, label = TIGHTEN_LABEL }: Readonly<{ fileId: string; pass: PassState; label?: string }>) {
  const { busy, error, run } = useRequest();
  return (
    <div className="mt-1">
      <button
        type="button"
        className={BUTTON}
        disabled={busy || pass.running}
        title={pass.running ? PASS_RUNNING_REASON : undefined}
        onClick={() => run(() => pass.start(fileId))}
      >
        {label}
      </button>
      <Refusal text={error} />
    </div>
  );
}

/** "Fix…", then the choice of the two fixes. */
function FixChoices({ findingId, partial, fix }: Readonly<{ findingId: string; partial: boolean; fix: PaneActions['fix'] }>) {
  const [open, setOpen] = useState(false);
  const { busy, error, run } = useRequest();
  return (
    <div className="mt-1">
      <div className="flex flex-wrap items-center gap-1.5">
        <button
          type="button"
          className={BUTTON}
          aria-expanded={open}
          disabled={partial}
          title={partial ? PARTIAL_REASON : undefined}
          onClick={() => setOpen(!open)}
        >
          {FIX_LABEL}
        </button>
        {open &&
          !partial &&
          (Object.keys(FIX_LABELS) as InstructionFixKind[]).map((kind) => (
            <button key={kind} type="button" className={BUTTON} disabled={busy} onClick={() => run(() => fix(findingId, kind))}>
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
      return finding.fileId ? <TightenButton fileId={finding.fileId} pass={actions.pass} label={PROPOSE_LABEL} /> : null;
    case 'wrong_tool':
    case 'drift': {
      const partial = report.repos.some((repo) => repo.repoId === finding.repoId && repo.partial);
      return <FixChoices findingId={finding.id} partial={partial} fix={actions.fix} />;
    }
    case 'missing':
    case 'broken':
    case 'risk':
      // Drafting is the agent section's (AgentSection); the others have no fix.
      return null;
  }
}
