import type { InstructionToolHome } from '../../api/client';

export const EMPTY_TITLE = 'No agent tool found on this machine';

/** Why the Familiars page has nothing to show: neither tool is set up here. */
export function EmptyState({ homes }: Readonly<{ homes: ReadonlyArray<InstructionToolHome> }>) {
  return (
    <div role="status" className="mx-auto max-w-[620px] rounded-[10px] border border-dashed border-[var(--arc-border)] px-6 py-5 text-center">
      <h2 className="mb-1.5 text-[15px] font-semibold text-[var(--arc-text-primary)]">{EMPTY_TITLE}</h2>
      <p className="text-[13px] text-[var(--arc-text-secondary)]">
        Arcanum looked for {homes.map((home) => home.dir).join(' and ')} and found neither. Familiars shows the sessions, worktrees and
        instructions of Claude Code and GitHub Copilot, so there is nothing to show yet.
      </p>
      <p className="mt-2 text-xs text-[var(--arc-text-muted)]">Install one below, sign in to it, then check again.</p>
    </div>
  );
}
