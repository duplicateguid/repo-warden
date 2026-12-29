import { useContext, useEffect, useState } from 'react';
import { PencilLine } from 'lucide-react';
import { api, type PRInfo, type PRDisplayFields } from '../api/client';
import { PRBadgesContext } from '../context/PRBadgesContext';
import { formatRelativeTime, PR_AGE } from '../lib/relativeTime';

interface PRBadgeProps {
  repoId: string;
  isGitHub: boolean;
  branch?: string;
  displayFields?: PRDisplayFields;
  hideWhenEmpty?: boolean;
  onPRLoaded?: (repoId: string, pr: PRInfo | null) => void;
}

const reviewStyles: Record<string, { label: string; color: string }> = {
  APPROVED: { label: '✓ Approved', color: 'text-[var(--arc-accent-green)]' },
  CHANGES_REQUESTED: { label: '✗ Changes', color: 'text-[var(--arc-accent-red)]' },
  REVIEW_REQUIRED: { label: '⏳ Review', color: 'text-[var(--arc-accent-gold)]' },
};

const ciStyles: Record<string, { dot: string }> = {
  pass: { dot: 'bg-[var(--arc-accent-green)]' },
  fail: { dot: 'bg-[var(--arc-accent-red)]' },
  pending: { dot: 'bg-[var(--arc-accent-gold)] animate-pulse' },
};

const defaultFields: PRDisplayFields = {
  review_decision: true,
  ci_status: true,
  diff_stats: true,
  age: true,
  target_branch: true,
  draft: true,
};

export function PRBadge({ repoId, isGitHub, branch, displayFields = defaultFields, hideWhenEmpty = false, onPRLoaded }: Readonly<PRBadgeProps>) {
  const [pr, setPR] = useState<PRInfo | null>(null);
  const [loaded, setLoaded] = useState(false);
  const badges = useContext(PRBadgesContext);

  useEffect(() => {
    // Without badges yet, the answer for every card is still on its way.
    if (!isGitHub || !badges) return;
    let cancelled = false;
    const show = (found: PRInfo | null) => {
      setPR(found);
      setLoaded(true);
      onPRLoaded?.(repoId, found);
    };
    const cached = badges[repoId];
    if (cached && cached.branch === branch) {
      show(cached.pr);
      return;
    }
    api.getRepoPR(repoId, branch)
      .then(({ pr }) => { if (!cancelled) show(pr); })
      .catch(() => { if (!cancelled) setLoaded(true); });
    return () => { cancelled = true; };
  }, [repoId, branch, isGitHub, badges]);

  if (!isGitHub) return null;

  if (!loaded || !pr) {
    if (hideWhenEmpty) return null;
    return <span className="text-[var(--arc-text-muted)]/40 text-[10px]">—</span>;
  }

  const f = displayFields;
  const review = f.review_decision && pr.reviewDecision ? reviewStyles[pr.reviewDecision] : null;
  const ci = f.ci_status && pr.checkStatus ? ciStyles[pr.checkStatus] : null;

  return (
    <a
      href={pr.url}
      target="_blank"
      rel="noopener noreferrer"
      className="flex items-center gap-1.5 px-2 py-1 rounded-sm bg-[var(--arc-accent-purple)]/10 text-[var(--arc-accent-purple)] text-[11px] leading-tight border border-[var(--arc-accent-purple)]/30 hover:bg-[var(--arc-accent-purple)]/20 transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] cursor-pointer whitespace-nowrap"
      title={`PR #${pr.number}: ${pr.title}`}
    >
      {f.draft && pr.isDraft && (
        <PencilLine className="w-3 h-3 text-[var(--arc-text-tertiary)]" role="img" aria-label="Draft PR" />
      )}
      <span className="font-medium">#{pr.number}</span>
      {review && (
        <span className={review.color}>{review.label}</span>
      )}
      {ci && (
        <span className={`inline-block w-1.5 h-1.5 rounded-full ${ci.dot}`} />
      )}
      {f.diff_stats && (pr.additions > 0 || pr.deletions > 0) && (
        <span>
          <span className="text-[var(--arc-accent-green)]">+{pr.additions}</span>
          {' '}
          <span className="text-[var(--arc-accent-red)]">−{pr.deletions}</span>
        </span>
      )}
      {f.age && pr.createdAt && (
        <span className="text-[var(--arc-text-tertiary)]">{formatRelativeTime(pr.createdAt, PR_AGE)}</span>
      )}
      {f.target_branch && pr.baseBranch && (
        <span className="text-[var(--arc-text-tertiary)]">→ {pr.baseBranch}</span>
      )}
    </a>
  );
}

export { defaultFields as defaultPRDisplayFields };
