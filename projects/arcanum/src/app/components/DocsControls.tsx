import { accentBadge } from '../lib/controls';
import { BookOpen, Loader2, Square } from 'lucide-react';
import { useDocsServer } from '../context/DocsServerContext';
import type { DocsState } from '../api/client';

const STOP_LABEL = 'Stop docs';
const SERVE_LABEL = 'Serve docs';
const ICON = 'h-3.5 w-3.5 shrink-0';
const CARD_BUTTON =
  'relative z-10 flex h-6 w-6 shrink-0 items-center justify-center rounded-sm transition-[color,opacity,background-color] ' +
  'duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] hover:bg-[var(--arc-border)]/50 focus-visible:opacity-100';
/** Serve button ink: quiet on the Ledger card, cyan on the Tarot card. */
const SERVE_TONE_QUIET = 'text-[var(--arc-text-tertiary)] hover:text-[var(--arc-text-primary)]';
export const SERVE_TONE_CYAN = 'text-[var(--arc-accent-cyan)]';
const CHIP = 'relative z-10 inline-flex shrink-0 items-center gap-1 rounded-sm border px-1.5 text-[11px] font-normal leading-5';
const CHIP_GREEN = accentBadge('green');
const CHIP_RED = accentBadge('red');
const CHIP_NEUTRAL = 'border-[var(--arc-border)] text-[var(--arc-text-secondary)]';

/** The host and port of a docs URL, for a compact label. */
export function docsHost(url: string | undefined): string {
  if (!url) return '';
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

/** ":1313" from a docs URL, or "" when it has no explicit port. */
export function docsPort(url: string | undefined): string {
  const host = docsHost(url);
  const colon = host.lastIndexOf(':');
  return colon === -1 ? '' : host.slice(colon);
}

function StopButton({ onStop, className }: Readonly<{ onStop: () => void; className: string }>) {
  return (
    <button
      type="button"
      aria-label={STOP_LABEL}
      title={STOP_LABEL}
      onClick={(e) => { e.stopPropagation(); onStop(); }}
      className={className}
    >
      <Square className={ICON} fill="currentColor" aria-hidden="true" />
    </button>
  );
}

function CardChip({ state }: Readonly<{ state: DocsState }>) {
  if (state.status === 'starting') {
    return (
      <span className={`${CHIP} ${CHIP_NEUTRAL}`}>
        <Loader2 className="h-3 w-3 animate-spin" aria-hidden="true" />
        Starting hugo…
      </span>
    );
  }
  if (state.status === 'failed') {
    return <span className={`${CHIP} ${CHIP_RED}`} title={state.error}>Docs failed</span>;
  }
  return (
    <a
      href={state.url}
      target="_blank"
      rel="noreferrer"
      onClick={(e) => e.stopPropagation()}
      title={`Open ${state.url}`}
      className={`${CHIP} ${CHIP_GREEN} hover:underline`}
    >
      Docs {docsPort(state.url)}
    </a>
  );
}

/**
 * The docs controls on a repo card. A repo with a Hugo site under docs/ gets a
 * Serve button on hover; while its docs are starting, running or failed the
 * card shows a chip instead, with a Stop button that stays visible.
 */
export function CardDocsControls({ repoId, hasDocs, tone = SERVE_TONE_QUIET }: Readonly<{ repoId: string; hasDocs?: boolean; tone?: string }>) {
  const { state, start, stop } = useDocsServer();
  if (!hasDocs) return null;

  if (state.repoId !== repoId || state.status === 'stopped') {
    return (
      <button
        type="button"
        aria-label={SERVE_LABEL}
        title="Serve docs (hugo serve in docs/)"
        onClick={(e) => { e.stopPropagation(); void start(repoId); }}
        className={`${CARD_BUTTON} ${tone} opacity-0 group-hover:opacity-100`}
      >
        <BookOpen className={ICON} aria-hidden="true" />
      </button>
    );
  }

  return (
    <>
      <CardChip state={state} />
      {state.status !== 'failed' && (
        <StopButton onStop={() => void stop()} className={`${CARD_BUTTON} text-[var(--arc-accent-red)]`} />
      )}
    </>
  );
}

/**
 * The docs server in the app header, on every page: which repo is being
 * served, a link to it, and a prominent Stop button. Nothing is shown when no
 * docs server is starting or running.
 */
export function HeaderDocsStatus() {
  const { state, stop } = useDocsServer();
  if (state.status !== 'starting' && state.status !== 'running') return null;
  const running = state.status === 'running';

  return (
    <div
      role="status"
      className="flex min-w-0 items-center gap-2.5 rounded-md border border-[var(--arc-accent-green)]/40 bg-[var(--arc-accent-green)]/10 py-1 pl-2.5 pr-1 text-xs text-[var(--arc-text-primary)]"
    >
      <span className="h-2 w-2 shrink-0 rounded-full bg-[var(--arc-accent-green)]" aria-hidden="true" />
      <span className="hidden truncate xl:inline">
        {running ? 'Docs running' : 'Docs starting'} · <b className="font-semibold">{state.repoName}</b>
      </span>
      {running && (
        <a href={state.url} target="_blank" rel="noreferrer" className="shrink-0 text-[var(--arc-accent-green)] underline underline-offset-2">
          {docsHost(state.url)}
        </a>
      )}
      <button
        type="button"
        onClick={() => void stop()}
        className="flex shrink-0 items-center gap-1.5 rounded-sm bg-[var(--arc-accent-red)] px-2 py-1 text-xs font-semibold leading-4 text-[var(--arc-bg-deep)] hover:bg-[var(--arc-accent-red)]/85"
      >
        <Square className="h-3 w-3" fill="currentColor" aria-hidden="true" />
        {STOP_LABEL}
      </button>
    </div>
  );
}
