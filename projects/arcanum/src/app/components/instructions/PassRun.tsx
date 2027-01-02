/** The running or failed agent pass, at the top of the details pane. */
import type { InstructionPass, InstructionsReport } from '../../api/client';
import { accentAction } from '../../lib/controls';
import { Visible } from './hiddenText';
import { TOOL_LABELS } from './instructionRows';
import { PaneSection } from './PaneSection';
import type { PassState } from './usePass';

export const PASS_SECTION = 'Agent';
export const CANCEL_LABEL = 'Cancel';
export const DISMISS_LABEL = 'Dismiss';
export const OUTPUT_LABEL = 'Agent output';
export const PASS_NOTE =
  'The agent cannot write or reach the network. When it ends, its draft appears under “Waiting for you”. Nothing is written until you approve it.';
const UNNAMED_FILE = 'a file';

const MS_PER_SECOND = 1000;
const SECONDS_PER_MINUTE = 60;

/** `0:42`: how long since the pass started. */
export function elapsed(startedAt: string, now = Date.now()): string {
  const seconds = Math.max(0, Math.floor((now - Date.parse(startedAt)) / MS_PER_SECOND));
  return `${Math.floor(seconds / SECONDS_PER_MINUTE)}:${String(seconds % SECONDS_PER_MINUTE).padStart(2, '0')}`;
}

function title(pass: InstructionPass, name: string): string {
  switch (pass.status) {
    case 'running':
      return `Shortening ${name} with ${TOOL_LABELS[pass.tool]}`;
    case 'failed':
      return `Could not shorten ${name}`;
    case 'stopped':
      return `Stopped shortening ${name}`;
    case 'succeeded':
      return `Shortened ${name}`;
  }
}

function Output({ lines }: Readonly<{ lines: string[] }>) {
  if (lines.length === 0) return null;
  return (
    <pre
      aria-label={OUTPUT_LABEL}
      // Focusable, so that the keyboard can scroll it.
      tabIndex={0}
      className="my-1.5 max-h-[150px] overflow-auto whitespace-pre-wrap break-words rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-deep)] px-2.5 py-2 font-mono text-[11.5px] text-[var(--arc-text-secondary)]"
    >
      {lines.map((line, index) => (
        // eslint-disable-next-line react/no-array-index-key -- lines never move
        <span key={index} className="block">
          <Visible text={line} />
        </span>
      ))}
    </pre>
  );
}

export function PassRun({ report, passes }: Readonly<{ report: InstructionsReport; passes: PassState }>) {
  const { pass, error, cancel, dismiss } = passes;
  if (!pass) return null;
  const name = report.files.find((file) => file.id === pass.fileId)?.name ?? UNNAMED_FILE;
  const running = pass.status === 'running';
  return (
    <PaneSection title={PASS_SECTION}>
      <div role="status" className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="min-w-0 break-words font-medium">
          <Visible text={title(pass, name)} />
        </span>
        {running && <span className="tabular-nums text-[var(--arc-text-muted)]">{elapsed(pass.startedAt)}</span>}
        <button type="button" className={`ml-auto ${accentAction('orange', 'sm')}`} onClick={running ? cancel : dismiss}>
          {running ? CANCEL_LABEL : DISMISS_LABEL}
        </button>
      </div>
      {[pass.error, error].filter(Boolean).map((text) => (
        <p key={text} role="alert" className="mt-1 break-words text-[var(--arc-text-primary)]">
          <Visible text={text} />
        </p>
      ))}
      <Output lines={pass.output} />
      {running && <p className="text-[var(--arc-text-muted)]">{PASS_NOTE}</p>}
    </PaneSection>
  );
}
