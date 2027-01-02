import { useLayoutEffect, useMemo, useRef, useState } from 'react';
import Convert from 'ansi-to-html';
import { toast } from 'sonner';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@loom/ui/dialog';
import type { Job } from '../../api/client';
import { accentAction, TOOLBAR_SECONDARY } from '../../lib/controls';
import { useJobOutput, MAX_OUTPUT_LINES, type JobOutput } from './useJobOutput';
import { isUnfinished } from './jobModel';

export const WAITING_TEXT = 'Waiting for output…';
export const NO_OUTPUT_TEXT = 'No output.';
export const COPIED_TEXT = 'Output copied';
export const COPY_FAILED_TEXT = 'Could not copy the output';
const TRUNCATED_TEXT = `Showing the last ${MAX_OUTPUT_LINES} lines.`;
const PRE_CLASS = 'overflow-auto whitespace-pre-wrap break-words rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-deep)] px-2.5 py-2 font-mono text-[11.5px] leading-[1.55] text-[var(--arc-text-secondary)]';
/** A scroll this close to the end still counts as at the end. */
const AT_END_PX = 8;
// eslint-disable-next-line no-control-regex
const ANSI_ESCAPES = /\u001b\[[0-9;?]*[A-Za-z]/g;

const placeholder = (job: Job, { ended }: JobOutput) => (isUnfinished(job) && !ended ? WAITING_TEXT : NO_OUTPUT_TEXT);

/** The output as it is, which follows its end until the reader scrolls away. */
function Log({ html, empty, className }: Readonly<{ html: string; empty: string; className: string }>) {
  const ref = useRef<HTMLPreElement>(null);
  const atEnd = useRef(true);
  useLayoutEffect(() => {
    if (ref.current && atEnd.current) ref.current.scrollTop = ref.current.scrollHeight;
  }, [html]);
  const onScroll = () => {
    const el = ref.current!;
    atEnd.current = el.scrollHeight - el.scrollTop - el.clientHeight <= AT_END_PX;
  };
  const shared = { ref, onScroll, 'aria-label': 'Output', tabIndex: 0, className: `${PRE_CLASS} ${className}` };
  if (!html) return <pre {...shared}>{empty}</pre>;
  // The converter escapes what the job printed.
  return <pre {...shared} dangerouslySetInnerHTML={{ __html: html }} />;
}

async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text);
    toast.success(COPIED_TEXT);
  } catch {
    toast.error(COPY_FAILED_TEXT);
  }
}

/** A job's output, standard output and error in one stream, followed live. */
export function JobOutputPanel({ job }: Readonly<{ job: Job }>) {
  const output = useJobOutput(job.id);
  const [full, setFull] = useState(false);
  const text = useMemo(() => output.lines.map((line) => line.line).join('\n'), [output.lines]);
  const html = useMemo(
    () => new Convert({ fg: 'var(--arc-text-secondary)', bg: 'var(--arc-bg-deep)', escapeXML: true }).toHtml(text),
    [text],
  );
  const empty = placeholder(job, output);

  return (
    <div className="flex flex-col gap-2">
      {output.truncated && <p className="text-xs text-[var(--arc-text-tertiary)]">{TRUNCATED_TEXT}</p>}
      {output.error && (
        <div role="alert" className="flex items-center gap-2 text-xs text-[var(--arc-text-primary)]">
          <span>{output.error}</span>
          <button type="button" onClick={output.retry} className={accentAction('cyan', 'sm')}>Retry</button>
        </div>
      )}
      <Log html={html} empty={empty} className="max-h-48" />
      <div className="flex gap-1.5">
        <button type="button" onClick={() => setFull(true)} className={TOOLBAR_SECONDARY}>Open full output</button>
        <button type="button" disabled={!text} onClick={() => void copy(text.replace(ANSI_ESCAPES, ''))} className={TOOLBAR_SECONDARY}>
          Copy
        </button>
      </div>
      <Dialog open={full} onOpenChange={setFull}>
        <DialogContent className="max-w-4xl sm:max-w-4xl" aria-describedby={undefined}>
          <DialogHeader>
            <DialogTitle className="truncate">Output of {job.label}</DialogTitle>
          </DialogHeader>
          <Log html={html} empty={empty} className="max-h-[70vh]" />
        </DialogContent>
      </Dialog>
    </div>
  );
}
