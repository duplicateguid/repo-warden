import { Fragment, type ReactNode } from 'react';
import { Bot } from 'lucide-react';
import type { SearchPRInfo, PRDisplayFields, PRLayout } from '../../api/client';
import { Checkbox } from '../Checkbox';

const DEPENDABOT = 'dependabot';

/**
 * Whether Dependabot opened the pull request. GitHub reports the author as
 * `dependabot[bot]` or `app/dependabot` depending on the API, and Dependabot's
 * branches always start with `dependabot/`.
 */
export function isDependabotPR(pr: SearchPRInfo): boolean {
  return pr.author.toLowerCase().includes(DEPENDABOT) || pr.headBranch.toLowerCase().startsWith(`${DEPENDABOT}/`);
}

export function formatAge(createdAt: string): string {
  const diff = Date.now() - new Date(createdAt).getTime();
  const mins = Math.floor(diff / 60000);
  if (mins < 60) return `${mins}m`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d`;
  const months = Math.floor(days / 30);
  return `${months}mo`;
}

const reviewStyles: Record<string, { label: string; color: string }> = {
  APPROVED: { label: '✓ Approved', color: 'text-[var(--arc-accent-green)]' },
  CHANGES_REQUESTED: { label: '✗ Changes', color: 'text-[var(--arc-accent-red)]' },
  REVIEW_REQUIRED: { label: '⏳ Review', color: 'text-[var(--arc-accent-gold)]' },
};

const ciStyles: Record<string, { dot: string; label: string }> = {
  pass: { dot: 'bg-[var(--arc-accent-green)]', label: 'Passing' },
  fail: { dot: 'bg-[var(--arc-accent-red)]', label: 'Failing' },
  pending: { dot: 'bg-[var(--arc-accent-gold)] animate-pulse', label: 'Pending' },
};

const ciPillStyles: Record<string, { dot: string; text: string; bg: string; short: string; long: string; pulse?: boolean }> = {
  pass: { dot: 'bg-[var(--arc-accent-green)]', text: 'text-[var(--arc-accent-green)]', bg: 'bg-[var(--arc-accent-green)]/12', short: 'Pass', long: 'CI Passing' },
  fail: { dot: 'bg-[var(--arc-accent-red)]', text: 'text-[var(--arc-accent-red)]', bg: 'bg-[var(--arc-accent-red)]/12', short: 'Fail', long: 'CI Failing' },
  pending: { dot: 'bg-[var(--arc-accent-gold)]', text: 'text-[var(--arc-accent-gold)]', bg: 'bg-[var(--arc-accent-gold)]/12', short: 'Pend', long: 'CI Pending', pulse: true },
};

const cardAccent: Record<string, string> = {
  pass: 'bg-[var(--arc-accent-green)]',
  fail: 'bg-[var(--arc-accent-red)]',
  pending: 'bg-[var(--arc-accent-gold)]',
};

export const DEFAULT_DISPLAY_FIELDS: PRDisplayFields = { review_decision: true, ci_status: true, diff_stats: true, age: true, target_branch: true, draft: true };

interface RowProps {
  pr: SearchPRInfo;
  layout: PRLayout;
  selected: boolean;
  onToggle: () => void;
  displayFields?: PRDisplayFields;
  expandedView?: boolean;
}

interface LayoutRowProps {
  pr: SearchPRInfo;
  f: PRDisplayFields;
  dependabot: boolean;
  selected: boolean;
  onToggle: () => void;
  expandedView?: boolean;
}

// ── shared presentational helpers ──────────────────────────────────────────

function PRSelectBox({ pr, selected, className }: Readonly<{ pr: SearchPRInfo; selected: boolean; className?: string }>) {
  return (
    <Checkbox
      checked={selected}
      onChange={() => {}}
      tabIndex={-1}
      aria-label={`Select ${pr.title}`}
      className={`pointer-events-none ${className ?? ''}`}
    />
  );
}

function PRTitleLink({ pr, className }: Readonly<{ pr: SearchPRInfo; className: string }>) {
  return (
    <a
      href={pr.url}
      target="_blank"
      rel="noopener noreferrer"
      className={`relative z-10 ${className}`}
      title={pr.title}
      onClick={(e) => e.stopPropagation()}
    >
      {pr.title}
    </a>
  );
}

function DependabotChip({ pr }: Readonly<{ pr: SearchPRInfo }>) {
  return (
    <span className="inline-flex items-center gap-1 text-[10px] text-[var(--arc-accent-blue)] px-1.5 py-px rounded-full bg-[var(--arc-accent-blue)]/12 whitespace-nowrap">
      <Bot className="w-2.5 h-2.5" />
      {pr.author}
    </span>
  );
}

function CIPill({ status, long, title }: Readonly<{ status: string; long?: boolean; title?: string }>) {
  const s = ciPillStyles[status];
  if (!s) return null;
  return (
    <span className={`inline-flex items-center gap-1.5 px-2 py-0.5 rounded-full text-[10px] font-semibold whitespace-nowrap ${s.text} ${s.bg}`} title={title}>
      <span className={`w-1.5 h-1.5 rounded-full ${s.dot} ${s.pulse ? 'animate-pulse' : ''}`} />
      {long ? s.long : s.short}
    </span>
  );
}

function ReviewLabel({ pr, show }: Readonly<{ pr: SearchPRInfo; show: boolean }>) {
  if (!show || !pr.reviewDecision) return null;
  const r = reviewStyles[pr.reviewDecision];
  if (!r) return null;
  return <span className={`text-[11px] font-semibold ${r.color}`}>{r.label}</span>;
}

function DiffStat({ pr, show }: Readonly<{ pr: SearchPRInfo; show: boolean }>) {
  if (!show || (pr.additions <= 0 && pr.deletions <= 0)) return null;
  return (
    <span className="tabular-nums whitespace-nowrap text-[11px]">
      <span className="text-[var(--arc-accent-green)]">+{pr.additions}</span>{' '}
      <span className="text-[var(--arc-accent-red)]">−{pr.deletions}</span>
    </span>
  );
}

function MetaText({ children }: Readonly<{ children: ReactNode }>) {
  return <span className="text-[var(--arc-text-tertiary)] text-[11px] whitespace-nowrap">{children}</span>;
}

function Sep() {
  return <span className="w-[3px] h-[3px] rounded-full bg-[var(--arc-border)] shrink-0" />;
}

function MetaDots({ items }: Readonly<{ items: { key: string; node: ReactNode }[] }>) {
  const real = items.filter(({ node }) => Boolean(node));
  return (
    <>
      {real.map(({ key, node }) => (
        <Fragment key={key}>
          <Sep />
          {node}
        </Fragment>
      ))}
    </>
  );
}

function BodySnippet({ pr, show, className }: Readonly<{ pr: SearchPRInfo; show?: boolean; className?: string }>) {
  if (!show || !pr.bodySnippet) return null;
  return <p className={`text-[11px] text-[var(--arc-text-tertiary)] line-clamp-2 leading-relaxed ${className ?? ''}`}>{pr.bodySnippet}</p>;
}

// ── per-group chrome ────────────────────────────────────────────────────────

function PRGridHeader() {
  return (
    <div className="grid grid-cols-[16px_92px_1fr_auto] gap-3 px-4 py-1.5 text-[10px] uppercase tracking-wider text-[var(--arc-text-tertiary)] bg-[var(--arc-bg-surface)]/25 border-t border-[var(--arc-border)]/45">
      <span />
      <span>Status</span>
      <span>Pull request</span>
      <span className="text-right">Diff · Age</span>
    </div>
  );
}

function PRRepoGroupBody({ layout, children }: Readonly<{ layout: PRLayout; children: ReactNode }>) {
  if (layout === 'b') {
    return <div className="px-3 py-2.5 flex flex-col gap-2.5">{children}</div>;
  }
  return <>{children}</>;
}

// ── layout dispatcher ───────────────────────────────────────────────────────

export function PRRow({ pr, layout, selected, onToggle, displayFields, expandedView }: Readonly<RowProps>) {
  const dependabot = isDependabotPR(pr);
  const f = displayFields ?? DEFAULT_DISPLAY_FIELDS;
  const rowProps: LayoutRowProps = { pr, f, dependabot, selected, onToggle, expandedView };

  switch (layout) {
    case 'a':
      return <PRRowA {...rowProps} />;
    case 'b':
      return <PRCardB {...rowProps} />;
    case 'c':
      return <PRRowC {...rowProps} />;
    case 'current':
      return <PRRowCurrent {...rowProps} />;
    default:
      return <PRRowCurrent {...rowProps} />;
  }
}

// ── Current — baseline single-pill list ─────────────────────────────────────

function PRRowCurrent({ pr, f, dependabot, selected, onToggle, expandedView }: Readonly<LayoutRowProps>) {
  const review = f.review_decision && pr.reviewDecision ? reviewStyles[pr.reviewDecision] : null;
  const ci = f.ci_status && pr.checkStatus ? ciStyles[pr.checkStatus] : null;

  return (
    <div
      className={`relative px-4 py-2 flex items-start gap-2 hover:bg-[var(--arc-bg-surface)]/50 transition-colors cursor-pointer ${selected ? 'bg-[var(--arc-accent-blue)]/5' : ''}`}
    >
      <button type="button" aria-label={`Toggle selection for PR #${pr.number}`} aria-pressed={selected} onClick={onToggle} className="absolute inset-0" />
      <PRSelectBox pr={pr} selected={selected} className="mt-1" />
      <div className="flex-1 min-w-0">
        <PRTitleLink pr={pr} className="text-xs text-[var(--arc-text-primary)] hover:text-[var(--arc-accent-cyan)] font-medium transition-colors line-clamp-1" />
        <BodySnippet pr={pr} show={expandedView} className="mt-0.5" />
        <div className="flex items-center gap-1.5 mt-1 flex-wrap">
          <span className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-sm bg-[var(--arc-accent-purple)]/10 text-[var(--arc-accent-purple)] text-[10px] leading-tight border border-[var(--arc-accent-purple)]/30 whitespace-nowrap">
            {f.draft && pr.isDraft && <span className="italic text-[var(--arc-text-tertiary)]">Draft</span>}
            <span className="font-medium">#{pr.number}</span>
            {dependabot
              ? <><Bot className="w-2.5 h-2.5 text-[var(--arc-accent-blue)]" /><span className="text-[var(--arc-accent-blue)]">{pr.author}</span></>
              : <span className="text-[var(--arc-text-tertiary)]">{pr.author}</span>}
            {review && <span className={review.color}>{review.label}</span>}
            {ci && <span className={`inline-block w-1.5 h-1.5 rounded-full ${ci.dot}`} title={ciStyles[pr.checkStatus]?.label} />}
            {f.diff_stats && (pr.additions > 0 || pr.deletions > 0) && (
              <span><span className="text-[var(--arc-accent-green)]">+{pr.additions}</span>{' '}<span className="text-[var(--arc-accent-red)]">−{pr.deletions}</span></span>
            )}
            {f.age && pr.createdAt && <span className="text-[var(--arc-text-tertiary)]">{formatAge(pr.createdAt)}</span>}
            {f.target_branch && pr.baseBranch && <span className="text-[var(--arc-text-tertiary)]">→ {pr.baseBranch}</span>}
          </span>
        </div>
      </div>
    </div>
  );
}

// ── Option A — Refined List ─────────────────────────────────────────────────

function PRRowA({ pr, f, dependabot, selected, onToggle, expandedView }: Readonly<LayoutRowProps>) {
  return (
    <div
      className={`relative px-4 py-2.5 flex items-start gap-2.5 border-t border-[var(--arc-border)]/45 hover:bg-[var(--arc-bg-surface)]/55 transition-colors cursor-pointer ${selected ? 'bg-[var(--arc-accent-blue)]/8 shadow-[inset_2px_0_0_var(--arc-accent-blue)]' : ''}`}
    >
      <button type="button" aria-label={`Toggle selection for PR #${pr.number}`} aria-pressed={selected} onClick={onToggle} className="absolute inset-0" />
      <PRSelectBox pr={pr} selected={selected} className="mt-0.5" />
      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-2 min-w-0">
          <span className="text-[11px] font-semibold text-[var(--arc-text-tertiary)] tabular-nums shrink-0">#{pr.number}</span>
          <PRTitleLink pr={pr} className="text-[12.5px] text-[var(--arc-text-primary)] hover:text-[var(--arc-accent-cyan)] font-medium transition-colors truncate" />
          {dependabot && <DependabotChip pr={pr} />}
        </div>
        <BodySnippet pr={pr} show={expandedView} className="mt-1 ml-px" />
        <div className="flex items-center gap-2.5 mt-1.5 flex-wrap">
          {f.ci_status && pr.checkStatus && <CIPill status={pr.checkStatus} long />}
          <ReviewLabel pr={pr} show={f.review_decision} />
          <MetaDots items={[
            { key: 'author', node: <MetaText>{pr.author}</MetaText> },
            { key: 'draft', node: f.draft && pr.isDraft ? <MetaText><span className="italic">Draft</span></MetaText> : null },
            { key: 'diff', node: <DiffStat pr={pr} show={f.diff_stats} /> },
            { key: 'age', node: f.age && pr.createdAt ? <MetaText>{formatAge(pr.createdAt)}</MetaText> : null },
            { key: 'target', node: f.target_branch && pr.baseBranch ? <MetaText>→ {pr.baseBranch}</MetaText> : null },
          ]} />
        </div>
      </div>
    </div>
  );
}

// ── Option B — Card Layout ──────────────────────────────────────────────────

function PRCardB({ pr, f, dependabot, selected, onToggle, expandedView }: Readonly<LayoutRowProps>) {
  const accent = (f.ci_status && pr.checkStatus && cardAccent[pr.checkStatus]) || 'bg-[var(--arc-border)]';
  return (
    <div
      className={`relative rounded-xl border pl-4 pr-3 py-3 overflow-hidden transition-colors cursor-pointer ${selected ? 'border-[var(--arc-accent-blue)]/35 bg-[var(--arc-accent-blue)]/8' : 'border-[var(--arc-border)] bg-[var(--arc-bg-surface)]/35 hover:border-[var(--arc-accent-cyan)]/40 hover:bg-[var(--arc-bg-surface)]/55'}`}
    >
      <button type="button" aria-label={`Toggle selection for PR #${pr.number}`} aria-pressed={selected} onClick={onToggle} className="absolute inset-0" />
      <span className={`absolute left-0 top-0 bottom-0 w-[3px] ${accent}`} />
      <div className="flex items-start gap-2.5">
        <PRSelectBox pr={pr} selected={selected} className="mt-0.5" />
        <PRTitleLink pr={pr} className="flex-1 min-w-0 text-[12.5px] text-[var(--arc-text-primary)] hover:text-[var(--arc-accent-cyan)] font-medium transition-colors line-clamp-2" />
        {dependabot && <DependabotChip pr={pr} />}
        <span className="text-[11px] font-semibold text-[var(--arc-text-tertiary)] tabular-nums shrink-0">#{pr.number}</span>
      </div>
      <BodySnippet pr={pr} show={expandedView} className="mt-1.5 ml-[26px]" />
      <div className="flex items-center gap-2.5 mt-2 ml-[26px] flex-wrap">
        {f.ci_status && pr.checkStatus && <CIPill status={pr.checkStatus} long />}
        <ReviewLabel pr={pr} show={f.review_decision} />
        <MetaText>{pr.author}</MetaText>
        {f.draft && pr.isDraft && <MetaText><span className="italic">Draft</span></MetaText>}
        <DiffStat pr={pr} show={f.diff_stats} />
        {(f.age && pr.createdAt) || (f.target_branch && pr.baseBranch) ? (
          <MetaText>
            {f.age && pr.createdAt ? formatAge(pr.createdAt) : ''}
            {f.age && pr.createdAt && f.target_branch && pr.baseBranch ? ' · ' : ''}
            {f.target_branch && pr.baseBranch ? `→ ${pr.baseBranch}` : ''}
          </MetaText>
        ) : null}
      </div>
    </div>
  );
}

// ── Option C — Status-Forward Grid ──────────────────────────────────────────

function PRRowC({ pr, f, dependabot, selected, onToggle, expandedView }: Readonly<LayoutRowProps>) {
  return (
    <div
      className={`relative grid grid-cols-[16px_92px_1fr_auto] items-center gap-3 px-4 py-2.5 border-t border-[var(--arc-border)]/45 hover:bg-[var(--arc-bg-surface)]/55 transition-colors cursor-pointer ${selected ? 'bg-[var(--arc-accent-blue)]/8' : ''}`}
    >
      <button type="button" aria-label={`Toggle selection for PR #${pr.number}`} aria-pressed={selected} onClick={onToggle} className="absolute inset-0" />
      <PRSelectBox pr={pr} selected={selected} />
      <span className="min-w-0">{f.ci_status && pr.checkStatus ? <CIPill status={pr.checkStatus} title={ciStyles[pr.checkStatus]?.label} /> : null}</span>
      <div className="min-w-0">
        <PRTitleLink pr={pr} className="block text-[12.5px] text-[var(--arc-text-primary)] hover:text-[var(--arc-accent-cyan)] font-medium transition-colors truncate" />
        <BodySnippet pr={pr} show={expandedView} className="mt-0.5" />
        <div className="flex items-center gap-2 mt-1 flex-wrap">
          <span className="text-[11px] text-[var(--arc-text-tertiary)] tabular-nums">#{pr.number}</span>
          {dependabot ? <DependabotChip pr={pr} /> : <MetaText>{pr.author}</MetaText>}
          <ReviewLabel pr={pr} show={f.review_decision} />
          {f.draft && pr.isDraft && <MetaText><span className="italic">Draft</span></MetaText>}
          {f.target_branch && pr.baseBranch && <MetaText>→ {pr.baseBranch}</MetaText>}
        </div>
      </div>
      <div className="flex items-center gap-3 justify-end">
        <DiffStat pr={pr} show={f.diff_stats} />
        {f.age && pr.createdAt && <MetaText>{formatAge(pr.createdAt)}</MetaText>}
      </div>
    </div>
  );
}

// ── repository group ────────────────────────────────────────────────────────

interface PRGroupProps {
  repoName: string;
  prs: SearchPRInfo[];
  layout: PRLayout;
  displayFields?: PRDisplayFields;
  expandedView?: boolean;
  isSelected: (pr: SearchPRInfo) => boolean;
  onToggle: (pr: SearchPRInfo) => void;
}

/**
 * One repository's pull requests in the chosen layout: the group heading, the
 * column header the grid layout needs, and a row per pull request. Shared by
 * the Pull Requests destination and the layout preview in Settings, so the
 * preview can never drift from the real list.
 */
export function PRGroup({ repoName, prs, layout, displayFields, expandedView, isSelected, onToggle }: Readonly<PRGroupProps>) {
  return (
    <div className="border-b border-[var(--arc-border)]/50">
      <div className="px-4 py-2 bg-[var(--arc-bg-surface)]/30">
        <span className="text-[11px] font-medium text-[var(--arc-text-secondary)]">{repoName}</span>
        <span className="text-[10px] text-[var(--arc-text-tertiary)] ml-2">({prs.length})</span>
      </div>
      {layout === 'c' && <PRGridHeader />}
      <PRRepoGroupBody layout={layout}>
        {prs.map((pr) => (
          <PRRow
            key={`${pr.repoFullName}#${pr.number}`}
            pr={pr}
            layout={layout}
            selected={isSelected(pr)}
            onToggle={() => onToggle(pr)}
            displayFields={displayFields}
            expandedView={expandedView}
          />
        ))}
      </PRRepoGroupBody>
    </div>
  );
}
