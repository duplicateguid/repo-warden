/** Placeholder rows while the first load of the pull request list is in flight. */
export function PRListSkeleton() {
  // Implicit role="status" via <output>; see RepoGridSkeleton.
  return (
    <output aria-label="Loading pull requests" className="block">
      {Array.from({ length: 6 }, (_, i) => (
        // Mirrors the real row grid below, so the layout doesn't jump when
        // the data lands.
        <div key={i} className="grid grid-cols-[16px_92px_1fr_auto] gap-3 items-center px-4 py-2.5 border-b border-[var(--arc-border)]/40">
          <div className="arc-skeleton h-3 w-3 rounded-full" />
          <div className="arc-skeleton h-3 w-16" />
          <div className="arc-skeleton h-3" style={{ width: `${58 + ((i * 13) % 34)}%` }} />
          <div className="arc-skeleton h-3 w-24" />
        </div>
      ))}
    </output>
  );
}
