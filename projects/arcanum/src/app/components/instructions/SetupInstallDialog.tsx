/**
 * The confirmation of an install of a missing part of the setup: the command,
 * what a preview says it would do, then the running output and how it ended.
 */
import { useEffect, useRef, type ReactNode } from 'react';
import { Dialog, DialogContent, DialogFooter, DialogHeader, DialogTitle } from '@loom/ui/dialog';
import type { InstructionSetupInstall, InstructionSetupPreview, InstructionSetupRow } from '../../api/client';
import { TOOLBAR_PRIMARY, TOOLBAR_SECONDARY } from '../../lib/controls';
import { useSetupInstall, type SetupInstallFlow, type SetupPhase } from './useSetupInstall';

export const PLAYBOOK_ID = 'playbook';
export const PREVIEW_LABEL = 'Preview';
export const INSTALL_LABEL = 'Install';
export const CANCEL_INSTALL_LABEL = 'Cancel install';
export const CHECKING = 'Checking…';
export const PREVIEWING = 'Previewing…';
export const STARTING = 'Starting…';
export const DRY_RUN_NOTE = "Preview runs this script with --dry-run first. Nothing is installed until you select Install.";
export const PREVIEW_NOTE = 'Nothing is installed until you select Install.';

const OUTCOMES: Record<InstructionSetupInstall['state'], string> = {
  idle: 'Not started',
  running: 'Installing…',
  succeeded: 'Installed',
  failed: 'The install failed',
  stopped: 'The install was stopped',
};

const SECTION = 'flex min-w-0 flex-col gap-1';
const LABEL = 'text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--arc-text-secondary)]';
const CODE =
  'max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] px-2.5 py-2 font-mono text-xs text-[var(--arc-text-primary)]';
const NOTE = 'text-xs text-[var(--arc-text-secondary)]';
const PROBLEM = 'text-xs text-[var(--arc-text-primary)]';

/** Lines of text, scrolled to the newest. */
function Lines({ label, lines }: Readonly<{ label: string; lines: string[] }>) {
  const box = useRef<HTMLPreElement>(null);
  useEffect(() => {
    if (box.current) box.current.scrollTop = box.current.scrollHeight;
  }, [lines]);
  if (lines.length === 0) return null;
  return (
    <div className={SECTION}>
      <h3 className={LABEL}>{label}</h3>
      {/* Focusable, so that the keyboard can scroll it. */}
      <pre ref={box} tabIndex={0} aria-label={label} className={CODE}>
        {lines.join('\n')}
      </pre>
    </div>
  );
}

function Problem({ text }: Readonly<{ text: string }>) {
  if (!text) return null;
  return (
    <p role="alert" className={PROBLEM}>
      {text}
    </p>
  );
}

function PreviewBody({ preview }: Readonly<{ preview: InstructionSetupPreview }>) {
  return (
    <>
      <Lines label="Commands that will run" lines={preview.commands} />
      {preview.script && <Lines label="Script" lines={[preview.script]} />}
      <Lines label="Dry run output" lines={preview.output} />
      <Problem text={preview.error} />
    </>
  );
}

function InstallBody({ install }: Readonly<{ install: InstructionSetupInstall }>) {
  return (
    <>
      <p role="status" className="text-sm text-[var(--arc-text-primary)]">
        {OUTCOMES[install.state]}
      </p>
      <Lines label="Output" lines={install.output} />
      <Problem text={install.error} />
    </>
  );
}

function CommandBody({ row }: Readonly<{ row: InstructionSetupRow }>) {
  return (
    <>
      <Lines label="Command" lines={[row.command]} />
      <p className={NOTE}>{row.id === PLAYBOOK_ID ? DRY_RUN_NOTE : PREVIEW_NOTE}</p>
    </>
  );
}

function Body({ row, phase }: Readonly<{ row: InstructionSetupRow; phase: SetupPhase }>) {
  switch (phase.name) {
    case 'checking':
      return <p className={NOTE}>{CHECKING}</p>;
    case 'command':
      return <CommandBody row={row} />;
    case 'previewing':
      return (
        <>
          <CommandBody row={row} />
          <p role="status" className={NOTE}>
            {PREVIEWING}
          </p>
        </>
      );
    case 'preview':
      return <PreviewBody preview={phase.preview} />;
    case 'starting':
      return (
        <>
          <PreviewBody preview={phase.preview} />
          <p role="status" className={NOTE}>
            {STARTING}
          </p>
        </>
      );
    case 'install':
      return <InstallBody install={phase.install} />;
  }
}

/** The action of the phase, if it has one. */
function action({ phase, preview, install, cancel, running }: SetupInstallFlow): ReactNode {
  const button = (label: string, run: () => void, primary = true) => (
    <button type="button" onClick={run} className={primary ? TOOLBAR_PRIMARY : TOOLBAR_SECONDARY}>
      {label}
    </button>
  );
  if (phase.name === 'command') return button(PREVIEW_LABEL, preview);
  if (phase.name === 'preview') {
    return phase.preview.error ? button(PREVIEW_LABEL, preview) : button(INSTALL_LABEL, install);
  }
  if (phase.name === 'install' && running) return button(CANCEL_INSTALL_LABEL, cancel, false);
  return null;
}

export function SetupInstallDialog({
  row,
  open,
  onClose,
  onEnded,
  returnFocus,
}: Readonly<{
  row: InstructionSetupRow;
  /** Hidden, the install is still followed. */
  open: boolean;
  /** `running` says that an install goes on. */
  onClose: (running: boolean) => void;
  onEnded: () => void;
  returnFocus: () => void;
}>) {
  const flow = useSetupInstall(row.id, onEnded);

  return (
    <Dialog open={open} onOpenChange={(next) => !next && onClose(flow.running)}>
      <DialogContent
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          returnFocus();
        }}
        className="flex max-h-[calc(100vh-7rem)] flex-col gap-3 whitespace-normal bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)] sm:max-w-[640px]"
      >
        <DialogHeader>
          <DialogTitle className="text-[15px]">Install {row.name}</DialogTitle>
        </DialogHeader>
        <div className="flex min-h-0 flex-col gap-3 overflow-auto">
          <Body row={row} phase={flow.phase} />
          <Problem text={flow.error} />
        </div>
        <DialogFooter>{action(flow)}</DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
