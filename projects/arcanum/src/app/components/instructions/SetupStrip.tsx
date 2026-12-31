import { useEffect, useState } from 'react';
import { Check, Copy, X } from 'lucide-react';
import { toast } from 'sonner';
import { api, type InstructionSetupRow } from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';

const LOAD_FAILED = 'The setup could not be checked';
const COPIED = 'Command copied';
const COPY_FAILED = 'Copy failed';
const ICON = 'h-3.5 w-3.5 shrink-0';

async function copyCommand(command: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(command);
    toast.success(COPIED);
  } catch (err) {
    toast.error(`${COPY_FAILED}: ${errorMessage(err, String(err))}`);
  }
}

function SetupChip({ row }: Readonly<{ row: InstructionSetupRow }>) {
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
      {!present && (
        <button
          type="button"
          onClick={() => void copyCommand(row.command)}
          aria-label={`Copy the command that installs ${row.name}`}
          title={row.command}
          className="inline-flex items-center gap-1 rounded [font-size:inherit] [line-height:inherit] text-[var(--arc-text-primary)] underline underline-offset-2"
        >
          <Copy aria-hidden="true" className={ICON} />
          Copy
        </button>
      )}
    </li>
  );
}

/**
 * The foot of the Instructions tab: which of the tools that work on instruction
 * files are installed, with the command for each that is not. Nothing is
 * installed from here. It is checked again when `checkedAt` changes.
 */
export function SetupStrip({ checkedAt }: Readonly<{ checkedAt: string }>) {
  const [rows, setRows] = useState<InstructionSetupRow[] | null>(null);
  const [error, setError] = useState('');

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
  }, [checkedAt]);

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
            <SetupChip key={row.id} row={row} />
          ))}
        </ul>
      )}
    </section>
  );
}
