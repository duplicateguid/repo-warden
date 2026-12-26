/** How each skin lays out the repository grid. */
import type { WorkspaceWidth } from '../lib/fonts';

const TAROT_GRID = 'grid gap-4 grid-cols-[repeat(auto-fill,minmax(14rem,1fr))]';

/**
 * Responsive column ladder for the wide Ledger card. The view fills the
 * workspace-width container (the shell caps that at a centered float), so
 * columns key off the configured width: the `wide`/`extra-wide` opt-in presets
 * earn a 5th column at the `2xl` breakpoint, while `compact`/`comfortable` stay
 * at 4 to match the 4K mockup's density at the ~1500px float.
 */
export function ledgerRepoGrid(workspaceWidth: WorkspaceWidth): string {
  const wideColumns = workspaceWidth === 'wide' || workspaceWidth === 'extra-wide';
  return `grid gap-3 grid-cols-1 md:grid-cols-2 xl:grid-cols-3 ${
    wideColumns ? '2xl:grid-cols-5' : '2xl:grid-cols-4'
  }`;
}

/** Tarot cards keep a playing-card shape: as many 14rem-wide cards as fit, whatever the preset. */
export function tarotRepoGrid(): string {
  return TAROT_GRID;
}
