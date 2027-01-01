import type { ReactNode } from 'react';

/** A titled part of the details pane. */
export function PaneSection({ title, children }: Readonly<{ title: string; children: ReactNode }>) {
  return (
    <section aria-label={title} className="mt-3 border-t border-[var(--arc-border)] pt-2">
      <h3 className="mb-1 text-[11px] font-semibold uppercase tracking-[0.06em] text-[var(--arc-text-muted)]">{title}</h3>
      {children}
    </section>
  );
}
