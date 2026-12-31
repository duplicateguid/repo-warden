import { useState, useRef, useEffect, useCallback } from 'react';
import { X, Zap, Loader2 } from 'lucide-react';
import { Sheet, SheetContent } from '@loom/ui/sheet';
import { SessionOutputPane } from './SessionOutputPane';
import { refreshJobs } from './jobs/jobStore';
import { type OutputLine } from '../lib/session-output';
import { useResumedCommand } from '../hooks/useResumedCommand';
import { FLEET_RUN_PREFIX } from '../lib/cantripPalette';
import { streamCommand, followCommand, buildStreamCallbacks, nowTimestamp, resumedCommandLine } from '../lib/command-stream';
import { UNKNOWN_CAUSE, errorMessage } from '../lib/errorMessage';

interface FleetPaneProps {
  open: boolean;
  onClose: () => void;
  /** Called when a command from before the page was loaded is picked up again. */
  onResume?: () => void;
  /** When set, auto-runs this command and then clears it. */
  pendingCommand?: string;
  onCommandConsumed?: () => void;
}

export function FleetPane({ open, onClose, onResume, pendingCommand, onCommandConsumed }: Readonly<FleetPaneProps>) {
  const [output, setOutput] = useState<OutputLine[]>([]);
  const [running, setRunning] = useState(false);
  const outputRef = useRef<HTMLDivElement>(null);

  // Auto-scroll while running
  useEffect(() => {
    if (running && outputRef.current) {
      outputRef.current.scrollTop = outputRef.current.scrollHeight;
    }
  }, [output, running]);

  const callbacks = buildStreamCallbacks(setOutput);

  // Read by the look for a command to resume, which outlasts a render.
  const busy = useRef(false);

  const show = async (line: OutputLine, stream: () => Promise<unknown>) => {
    busy.current = true;
    setOutput(prev => [...prev, ...(prev.length > 0 ? [{ text: '', stream: 'separator' }] : []), line]);
    setRunning(true);
    try {
      await stream();
    } catch (err) {
      setOutput(prev => [...prev, { text: `Error: ${errorMessage(err, UNKNOWN_CAUSE)}`, stream: 'stderr' }]);
    } finally {
      busy.current = false;
      setRunning(false);
    }
  };

  useResumedCommand({
    // The clusters view runs commands without a repository too, and shows its own.
    picks: job => !busy.current && job.label.startsWith(FLEET_RUN_PREFIX),
    resume: (job, signal) => {
      onResume?.();
      return show(resumedCommandLine(job), () => followCommand({ job, signal, ...callbacks }));
    },
  });

  const runCommand = useCallback(async (cmd: string) => {
    if (running) return;

    await show({ text: `$ ${cmd}`, stream: 'command', timestamp: nowTimestamp() }, () => streamCommand({
      command: cmd,
      repo: '/tmp',
      source: 'fleet',
      ...callbacks,
      onJob: () => void refreshJobs(),
    }));
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [running]);

  // Auto-run pending command when pane opens
  useEffect(() => {
    if (open && pendingCommand) {
      // One picked while another runs is dropped, and said to be: starting it
      // later would run it when nobody expects it.
      if (busy.current) setOutput(prev => [...prev, { text: `Not started: ${pendingCommand} (a run is already in progress)`, stream: 'stderr' }]);
      else runCommand(pendingCommand);
      onCommandConsumed?.();
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, pendingCommand]);

  return (
    <Sheet open={open} onOpenChange={(isOpen) => { if (!isOpen) onClose(); }} modal={false}>
      <SheetContent
        side="right"
        floating
        className="bg-[var(--arc-bg-deep)]/95 backdrop-blur-xl border-l-0 p-0 flex flex-col [&>button]:hidden"
        style={{ width: 'clamp(500px, 30vw, 800px)' }}
        onInteractOutside={(e) => e.preventDefault()}
        onEscapeKeyDown={onClose}
      >
        {/* Header */}
        <div className="flex items-center justify-between px-4 py-3 border-b border-[var(--arc-border)]">
          <div className="flex items-center gap-2">
            <Zap className="w-4 h-4 text-[var(--arc-accent-gold)]" />
            <h2 className="text-[var(--arc-text-primary)] font-semibold text-sm">Fleet Operations</h2>
            {running && <Loader2 className="w-3.5 h-3.5 text-[var(--arc-accent-cyan)] animate-spin" />}
          </div>
          <div className="flex items-center gap-2">
            {output.length > 0 && (
              <button
                onClick={() => setOutput([])}
                disabled={running}
                className="text-[10px] text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] disabled:opacity-40 transition-colors px-2 py-1"
              >
                Clear
              </button>
            )}
            <button onClick={onClose} className="text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] transition-colors">
              <X className="w-4 h-4" />
            </button>
          </div>
        </div>

        <SessionOutputPane
          output={output}
          running={running}
          emptyMessage="Fleet command output will appear here"
          outputRef={outputRef}
        />
      </SheetContent>
    </Sheet>
  );
}
