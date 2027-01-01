import { useCallback, useEffect, useRef, useState } from 'react';
import { Check, Copy, Download, X } from 'lucide-react';
import { toast } from 'sonner';
import { api, type InstructionSetupRow, type InstructionTool } from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';
import { SetupInstallDialog } from './SetupInstallDialog';

const LOAD_FAILED = 'The setup could not be checked';
const COPIED = 'Command copied';
const COPY_FAILED = 'Copy failed';
const ICON = 'h-3.5 w-3.5 shrink-0';
const CHIP_ACTION =
  'inline-flex items-center gap-1 rounded [font-size:inherit] [line-height:inherit] text-[var(--arc-text-primary)] underline underline-offset-2';

async function copyCommand(command: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(command);
    toast.success(COPIED);
  } catch (err) {
    toast.error(`${COPY_FAILED}: ${errorMessage(err, String(err))}`);
  }
}

function CopyButton({ row }: Readonly<{ row: InstructionSetupRow }>) {
  return (
    <button
      type="button"
      onClick={() => void copyCommand(row.command)}
      aria-label={`Copy the command that installs ${row.name}`}
      title={row.command}
      className={CHIP_ACTION}
    >
      <Copy aria-hidden="true" className={ICON} />
      Copy
    </button>
  );
}

/**
 * The Install button of a part, and its dialog. The dialog stays mounted while an
 * install runs, also when closed or when the row has become present.
 */
function InstallAction({ row, onEnded }: Readonly<{ row: InstructionSetupRow; onEnded: () => void }>) {
  const [dialog, setDialog] = useState<'none' | 'open' | 'hidden'>('none');
  const button = useRef<HTMLButtonElement>(null);
  const offered = row.state === 'missing' && row.installable;
  return (
    <>
      {offered && (
        <button
          ref={button}
          type="button"
          onClick={() => setDialog('open')}
          aria-label={`Install ${row.name}`}
          className={CHIP_ACTION}
        >
          <Download aria-hidden="true" className={ICON} />
          Install
        </button>
      )}
      {dialog !== 'none' && (
        <SetupInstallDialog
          row={row}
          open={dialog === 'open'}
          onClose={(running) => setDialog(running ? 'hidden' : 'none')}
          onEnded={onEnded}
          returnFocus={() => button.current?.focus()}
        />
      )}
    </>
  );
}

function SetupChip({ row, onEnded }: Readonly<{ row: InstructionSetupRow; onEnded: () => void }>) {
  const present = row.state === 'present';
  const Glyph = present ? Check : X;
  return (
    <li className="inline-flex h-7 max-w-full items-center gap-1.5 whitespace-nowrap rounded-full border border-[var(--arc-border)] px-2.5 text-xs">
      <Glyph
        role="img"
        aria-label={present ? 'Installed' : 'Missing'}
        className={`${ICON} ${present ? 'text-[var(--arc-accent-green)]' : 'text-[var(--arc-text-tertiary)]'}`}
      />
      <span className="text-[var(--arc-text-primary)]">{row.name}</span>
      <span className="truncate tabular-nums text-[var(--arc-text-secondary)]" title={row.detail}>
        {row.detail}
      </span>
      {!present && !row.installable && <CopyButton row={row} />}
      <InstallAction row={row} onEnded={onEnded} />
    </li>
  );
}

const isMissing = ({ state }: InstructionSetupRow) => state === 'missing';

/** Missing for the tool that the page is not about, and for that one only. */
const isOptional = ({ tool }: InstructionSetupRow, activeTool: InstructionTool) => tool !== '' && tool !== activeTool;

/** `Setup: 1 optional part missing`, for a strip where nothing else is. */
function foldedText(rows: ReadonlyArray<InstructionSetupRow>): string {
  const missing = rows.filter(isMissing).length;
  if (missing === 0) return 'Setup: everything is in place';
  return `Setup: ${missing} optional ${missing === 1 ? 'part' : 'parts'} missing`;
}

/** The rows of the setup, read when `checkedAt` changes and when `onEnded` says that an install has ended. */
function useSetupRows(checkedAt: string, onInstalled?: () => void) {
  const [rows, setRows] = useState<InstructionSetupRow[] | null>(null);
  const [error, setError] = useState('');
  const [installs, setInstalls] = useState(0);
  const onEnded = useCallback(() => {
    setInstalls((count) => count + 1);
    onInstalled?.();
  }, [onInstalled]);

  useEffect(() => {
    let current = true;
    api
      .getInstructionsSetup()
      .then((next) => {
        if (!current) return;
        setRows(next);
        setError('');
      })
      .catch((err: unknown) => {
        if (current) setError(errorMessage(err, LOAD_FAILED));
      });
    return () => {
      current = false;
    };
  }, [checkedAt, installs]);

  return { rows, error, onEnded };
}

const TITLE_CLASS = 'text-[10.5px] font-semibold uppercase tracking-[0.08em] text-[var(--arc-text-secondary)]';
const TOGGLE_CLASS = 'text-xs text-[var(--arc-text-secondary)] hover:text-[var(--arc-text-primary)]';

/**
 * The foot of the Instructions tab: which of the tools that work on instruction
 * files are installed. A missing one is installed from here after a preview, or
 * else its command is copied. It is checked again when `checkedAt` changes and
 * when an install ends, which also calls `onInstalled` to reload the report.
 *
 * With everything that `activeTool` needs in place it is one line, until the user
 * opens it. Without an `activeTool` it is always open.
 */
export function SetupStrip({ checkedAt, activeTool, onInstalled }: Readonly<{
  checkedAt: string;
  activeTool?: InstructionTool;
  onInstalled?: () => void;
}>) {
  const { rows, error, onEnded } = useSetupRows(checkedAt, onInstalled);
  const [opened, setOpened] = useState(false);
  const foldable = rows !== null && activeTool !== undefined && !error && rows.filter(isMissing).every((row) => isOptional(row, activeTool));
  // What an install ends with is still to be read, so the strip does not fold over it.
  const keepOpen = rows !== null && !foldable;
  useEffect(() => {
    if (keepOpen) setOpened(true);
  }, [keepOpen]);

  if (!rows && !error) return null;

  const open = !foldable || opened;
  const inPlace = rows?.filter((row) => !isMissing(row)).length;
  return (
    <section aria-label="Setup" className="flex shrink-0 flex-col gap-1.5 border-t border-[var(--arc-border)] px-4 py-2">
      {open && (
        <div className="flex items-center justify-between gap-3">
          <h2 className={TITLE_CLASS}>
            Setup{rows && ` (${inPlace} of ${rows.length} in place)`}
          </h2>
          {foldable && (
            <button type="button" aria-expanded="true" aria-label="Hide the setup" onClick={() => setOpened(false)} className={TOGGLE_CLASS}>
              <span className="underline underline-offset-2">hide</span>
            </button>
          )}
        </div>
      )}
      {!open && rows && (
        <button type="button" aria-expanded="false" onClick={() => setOpened(true)} className={`self-start text-left ${TOGGLE_CLASS}`}>
          {foldedText(rows)} · <span className="underline underline-offset-2">show</span>
        </button>
      )}
      {error && (
        <p className="text-xs text-[var(--arc-text-primary)]">
          {LOAD_FAILED}: {error}
        </p>
      )}
      {rows && (
        // Kept while it is folded, since an install that runs is followed from its row.
        <ul className={open ? 'flex flex-wrap gap-2' : 'hidden'}>
          {rows.map((row) => (
            <SetupChip key={row.id} row={row} onEnded={onEnded} />
          ))}
        </ul>
      )}
    </section>
  );
}
