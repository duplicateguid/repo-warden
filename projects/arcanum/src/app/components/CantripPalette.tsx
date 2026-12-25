import { useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { ChevronDown, GitBranch, Layers, Lock, Trash2 } from 'lucide-react';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@loom/ui/dialog';
import {
  ALL_REPOSITORIES,
  filterEntries,
  filterTargets,
  groupEntries,
  type HiddenEntry,
  type PaletteEntry,
  type PaletteTarget,
} from '../lib/cantripPalette';

const KEY_DOWN = 'ArrowDown';
const KEY_UP = 'ArrowUp';
const KEY_ENTER = 'Enter';
const KEY_TAB = 'Tab';

const ROW_BASE = 'flex w-full items-center gap-3 rounded-md px-2.5 py-1.5 text-left text-[13px] font-normal leading-5';
const ROW_ACTIVE = 'bg-[var(--arc-bg-hover)] text-[var(--arc-text-primary)]';
const ROW_IDLE = 'text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)]/60 hover:text-[var(--arc-text-primary)]';
const GROUP_LABEL = 'px-2.5 pt-3 pb-1 text-[10px] font-medium uppercase tracking-[0.08em] text-[var(--arc-text-tertiary)]';
const HINT = 'text-[11px] font-normal leading-4 text-[var(--arc-text-tertiary)]';
const KEYCAP = 'rounded-sm border border-[var(--arc-border)] px-1 font-mono text-[10px] leading-4 text-[var(--arc-text-secondary)]';
const FOOTER_BUTTON = 'text-[11px] font-normal leading-4 underline-offset-2 hover:underline';
const EMPTY_NOTE = 'px-2.5 pt-3 pb-1 text-[13px] text-[var(--arc-text-tertiary)]';
const CHIP = 'flex shrink-0 items-center gap-1.5 rounded-md border border-[var(--arc-accent-cyan)]/40 px-2 py-0.5 text-xs font-normal leading-5 text-[var(--arc-text-primary)] hover:border-[var(--arc-accent-cyan)]';
const ICON = 'h-3 w-3 shrink-0';

interface CantripPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The repository the cantrips run on, or null for every repository. */
  target: PaletteTarget | null;
  /** Every repository the palette can be pointed at. */
  targets: PaletteTarget[];
  onTargetChange: (id: string | null) => void;
  runnable: PaletteEntry[];
  hidden: HiddenEntry[];
  onRun: (entry: PaletteEntry) => void;
  /** Offered only while a repository is the target. */
  onDeleteRepo?: () => void;
}

/** Step through a list of `count` rows, wrapping at both ends. */
export function stepIndex(current: number, delta: number, count: number): number {
  if (count === 0) return 0;
  return (current + delta + count) % count;
}

/** A cantrip that cannot run here: explained, never launchable. */
function HiddenRow({ entry }: Readonly<{ entry: HiddenEntry }>) {
  return (
    <li className="flex items-center gap-3 px-2.5 py-1.5 text-[13px] leading-5 text-[var(--arc-text-tertiary)]">
      <Lock className={ICON} aria-hidden="true" />
      <span className="min-w-0 flex-1 truncate">{entry.label}</span>
      <span className="shrink-0 text-[11px]">{entry.reason}</span>
    </li>
  );
}

function HiddenList({ title, entries }: Readonly<{ title: string; entries: HiddenEntry[] }>) {
  if (entries.length === 0) return null;
  return (
    <section aria-label={title}>
      <div className={GROUP_LABEL}>{title}</div>
      <ul>
        {entries.map((entry) => (
          <HiddenRow key={entry.name} entry={entry} />
        ))}
      </ul>
    </section>
  );
}

interface RunnableListProps {
  entries: PaletteEntry[];
  activeName: string | undefined;
  onRun: (entry: PaletteEntry) => void;
}

function RunnableList({ entries, activeName, onRun }: Readonly<RunnableListProps>) {
  return (
    <>
      {groupEntries(entries).map(([group, items]) => (
        <section key={group} aria-label={group}>
          <div className={GROUP_LABEL}>{group}</div>
          {items.map((entry) => (
            <button
              key={entry.name}
              type="button"
              aria-current={entry.name === activeName ? 'true' : undefined}
              onClick={() => onRun(entry)}
              className={`${ROW_BASE} ${entry.name === activeName ? ROW_ACTIVE : ROW_IDLE}`}
            >
              <span className="min-w-0 flex-1 truncate">{entry.label}</span>
              {entry.cantrip.confirm && (
                <span className="shrink-0 rounded-sm border border-[var(--arc-border)] px-1.5 text-[10px] leading-4 text-[var(--arc-text-tertiary)]">
                  asks first
                </span>
              )}
            </button>
          ))}
        </section>
      ))}
    </>
  );
}

/** One choice in the target picker: every repository, or one of them. */
interface TargetOption {
  id: string | null;
  name: string;
}

interface TargetListProps {
  options: TargetOption[];
  activeIndex: number;
  currentId: string | null;
  onPick: (id: string | null) => void;
}

function TargetList({ options, activeIndex, currentId, onPick }: Readonly<TargetListProps>) {
  if (options.length === 0) return <div className={EMPTY_NOTE}>No repositories match</div>;
  return (
    <section aria-label="Run on">
      <div className={GROUP_LABEL}>Run on</div>
      {options.map((option, index) => {
        const Icon = option.id === null ? Layers : GitBranch;
        return (
          <button
            key={option.id ?? ALL_REPOSITORIES}
            type="button"
            aria-current={index === activeIndex ? 'true' : undefined}
            onClick={() => onPick(option.id)}
            className={`${ROW_BASE} ${index === activeIndex ? ROW_ACTIVE : ROW_IDLE}`}
          >
            <Icon className={ICON} aria-hidden="true" />
            <span className="min-w-0 flex-1 truncate">{option.name}</span>
            {option.id === currentId && <span className="shrink-0 text-[11px] text-[var(--arc-text-tertiary)]">current</span>}
          </button>
        );
      })}
    </section>
  );
}

function Keycap({ keys, label }: Readonly<{ keys: string[]; label: string }>) {
  return (
    <span className="flex items-center gap-1">
      {keys.map((key) => (
        <kbd key={key} className={KEYCAP}>{key}</kbd>
      ))}
      {label}
    </span>
  );
}

/** Every repository first, then the repositories matching the query. */
function targetOptions(targets: PaletteTarget[], query: string): TargetOption[] {
  const all: TargetOption = { id: null, name: ALL_REPOSITORIES };
  const repos = filterTargets(targets, query);
  const needle = query.trim().toLowerCase();
  return !needle || ALL_REPOSITORIES.toLowerCase().includes(needle) ? [all, ...repos] : repos;
}

/**
 * Searchable list of cantrips for a target: every repository (the fleet
 * cantrips) or one repository. The target shows as a chip beside the search
 * box; Tab or a click on it swaps the list for a repository picker. Cantrips
 * that cannot run on the target are left out; a footer says how many are held
 * back and reveals why on request.
 */
export function CantripPalette({
  open, onOpenChange, target, targets, onTargetChange, runnable, hidden, onRun, onDeleteRepo,
}: Readonly<CantripPaletteProps>) {
  const [query, setQuery] = useState('');
  const [active, setActive] = useState(0);
  const [showWhy, setShowWhy] = useState(false);
  const [picking, setPicking] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  const targetName = target?.name ?? ALL_REPOSITORIES;
  const matches = useMemo(() => filterEntries(runnable, query), [runnable, query]);
  const hiddenMatches = useMemo(
    () => (query.trim() ? filterEntries(hidden, query) : []),
    [hidden, query],
  );
  const options = useMemo(() => targetOptions(targets, query), [targets, query]);
  const activeEntry = matches[Math.min(active, matches.length - 1)];
  const activeOption = Math.min(active, Math.max(options.length - 1, 0));

  const reset = (nextPicking: boolean) => {
    setPicking(nextPicking);
    setQuery('');
    setActive(0);
    inputRef.current?.focus();
  };

  const pickTarget = (id: string | null) => {
    onTargetChange(id);
    setShowWhy(false);
    reset(false);
  };

  const submit = () => {
    if (picking) {
      const option = options[activeOption];
      if (option) pickTarget(option.id);
    } else if (activeEntry) {
      onRun(activeEntry);
    }
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === KEY_DOWN || e.key === KEY_UP) {
      e.preventDefault();
      const count = picking ? options.length : matches.length;
      setActive((i) => stepIndex(Math.min(i, Math.max(count - 1, 0)), e.key === KEY_DOWN ? 1 : -1, count));
    } else if (e.key === KEY_ENTER) {
      e.preventDefault();
      submit();
    } else if (e.key === KEY_TAB && !e.shiftKey) {
      e.preventDefault();
      reset(!picking);
    }
  };

  const nothingFound = matches.length === 0 && hiddenMatches.length === 0;
  const TargetIcon = target ? GitBranch : Layers;

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        onOpenAutoFocus={(e) => {
          // The chip is the first focusable control; typing must go to the search box.
          e.preventDefault();
          inputRef.current?.focus();
        }}
        onEscapeKeyDown={(e) => {
          if (!picking) return;
          e.preventDefault();
          reset(false);
        }}
        className="gap-0 overflow-hidden p-0 sm:max-w-lg bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)]"
      >
        <DialogTitle className="sr-only">Cantrips for {targetName}</DialogTitle>
        <DialogDescription className="sr-only">
          Search and run a cantrip on {targetName}. Press Tab to choose a different repository.
        </DialogDescription>
        <div className="flex items-center gap-2.5 border-b border-[var(--arc-border)] px-4 py-3 pr-11">
          <button
            type="button"
            aria-label={`Run on: ${targetName}. Change target`}
            aria-expanded={picking}
            title="Change target (Tab)"
            onClick={() => reset(!picking)}
            className={CHIP}
          >
            <TargetIcon className={`${ICON} text-[var(--arc-accent-cyan)]`} aria-hidden="true" />
            <span className="max-w-[10rem] truncate">{targetName}</span>
            <ChevronDown className={ICON} aria-hidden="true" />
          </button>
          <input
            ref={inputRef}
            aria-label={picking ? 'Search repositories' : 'Search cantrips'}
            placeholder={picking ? 'Choose where to run' : 'Run a cantrip'}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setActive(0);
            }}
            onKeyDown={handleKeyDown}
            className="min-w-0 flex-1 bg-transparent text-sm leading-6 outline-none placeholder:text-[var(--arc-text-tertiary)]"
          />
        </div>
        <div className="max-h-[50vh] overflow-y-auto px-1.5 pb-2">
          {picking ? (
            <TargetList options={options} activeIndex={activeOption} currentId={target?.id ?? null} onPick={pickTarget} />
          ) : (
            <>
              <RunnableList entries={matches} activeName={activeEntry?.name} onRun={onRun} />
              <HiddenList title={`Can't run on ${targetName}`} entries={hiddenMatches} />
              {nothingFound && (
                <div className={EMPTY_NOTE}>{query.trim() ? 'No cantrips match' : 'No actions available'}</div>
              )}
              {showWhy && !query.trim() && <HiddenList title="Not available" entries={hidden} />}
            </>
          )}
        </div>
        <div className={`flex items-center gap-3 border-t border-[var(--arc-border)] px-4 py-2 ${HINT}`}>
          <Keycap keys={['Tab']} label={picking ? 'back to cantrips' : 'change target'} />
          <Keycap keys={['↵']} label={picking ? 'choose' : 'run'} />
          {!picking && hidden.length > 0 && (
            <span className="flex items-center gap-1.5">
              <span>{hidden.length} not available</span>
              <button
                type="button"
                aria-expanded={showWhy}
                onClick={() => setShowWhy((v) => !v)}
                className={`${FOOTER_BUTTON} text-[var(--arc-text-secondary)]`}
              >
                {showWhy ? 'Hide' : 'Show why'}
              </button>
            </span>
          )}
          <span className="flex-1" />
          {!picking && onDeleteRepo && (
            <button
              type="button"
              onClick={onDeleteRepo}
              className={`${FOOTER_BUTTON} flex items-center gap-1 text-[var(--arc-accent-red)]`}
            >
              <Trash2 className={ICON} aria-hidden="true" />
              Delete Repository
            </button>
          )}
        </div>
      </DialogContent>
    </Dialog>
  );
}
