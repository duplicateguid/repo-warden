import { useCallback, useEffect, useRef, useState } from 'react';
import { Check, Copy, Download, Play, X } from 'lucide-react';
import { toast } from 'sonner';
import { api, type InstructionSetupRow } from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';
import { SetupInstallDialog } from './SetupInstallDialog';
import { startSetupPart } from './startSetupPart';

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

/** The Start button of a part that is installed and does not run, which is pueue only. */
function StartAction({ row, onEnded }: Readonly<{ row: InstructionSetupRow; onEnded: () => void }>) {
  const [starting, setStarting] = useState(false);
  const start = async () => {
    setStarting(true);
    try {
      await startSetupPart(row.id);
    } catch (err) {
      toast.error(`${row.name} was not started: ${errorMessage(err, String(err))}`);
    }
    setStarting(false);
    onEnded();
  };
  return (
    <button
      type="button"
      disabled={starting}
      onClick={() => void start()}
      aria-label={`Start ${row.name}`}
      className={CHIP_ACTION}
    >
      <Play aria-hidden="true" className={ICON} />
      {starting ? 'Starting…' : 'Start'}
    </button>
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
      {present && row.installable && <StartAction row={row} onEnded={onEnded} />}
      <InstallAction row={row} onEnded={onEnded} />
    </li>
  );
}

/**
 * The foot of the Instructions tab: which of the tools that work on instruction
 * files are installed. A missing one is installed from here after a preview, or
 * else its command is copied. It is checked again when `checkedAt` changes and
 * when an install ends, which also calls `onInstalled` to reload the report.
 */
export function SetupStrip({ checkedAt, onInstalled }: Readonly<{ checkedAt: string; onInstalled?: () => void }>) {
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

  if (!rows && !error) return null;

  const inPlace = rows?.filter((row) => row.state === 'present').length;
  return (
    <section aria-label="Setup" className="flex shrink-0 flex-col gap-1.5 border-t border-[var(--arc-border)] px-4 py-2">
      <h2 className="text-[10.5px] font-semibold uppercase tracking-[0.08em] text-[var(--arc-text-secondary)]">
        Setup{rows && ` (${inPlace} of ${rows.length} in place)`}
      </h2>
      {error && (
        <p className="text-xs text-[var(--arc-text-primary)]">
          {LOAD_FAILED}: {error}
        </p>
      )}
      {rows && (
        <ul className="flex flex-wrap gap-2">
          {rows.map((row) => (
            <SetupChip key={row.id} row={row} onEnded={onEnded} />
          ))}
        </ul>
      )}
    </section>
  );
}
