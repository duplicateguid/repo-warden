import { useMemo, type ReactNode } from 'react';
import {
  Filter,
  X,
  Loader2,
  ArrowUpDown,
  Pin,
  RotateCcw,
  FolderPlus,
  BookOpen,
} from 'lucide-react';
import { RepoCard } from '../components/RepoCard';
import { RepoCardTarot } from '../components/RepoCardTarot';
import { FleetMenu } from '../components/FleetMenu';
import { TopbarActions, useTopbar } from '../shell/ShellContext';
import { useAppearance } from '../context/AppearanceContext';
import { BADGE_SKIN, TOOLBAR_ICON, TOOLBAR_PRIMARY, sectionIconButton, toolbarIconButton } from '../lib/controls';
import type { CardStyle, WorkspaceWidth } from '../lib/fonts';
import { useSkin } from '../skins/useSkin';
import type { RepoWorkspace, SortMode } from './useRepoWorkspace';

/**
 * Responsive column ladder for the repository card grid. The view itself fills
 * the workspace-width container (the shell caps that at a centered float — see
 * {@link WORKSPACE_WIDTHS}), so columns key off the configured width: the
 * `wide`/`extra-wide` opt-in presets earn a 5th column at the `2xl` breakpoint,
 * while the canonical `compact`/`comfortable` widths stay at 4 to match the 4K
 * mockup's density at the ~1500px float.
 */
const TAROT_GRID = 'grid gap-4 grid-cols-[repeat(auto-fill,minmax(14rem,1fr))]';

export function repoGridColumnsClass(workspaceWidth: WorkspaceWidth, cardStyle: CardStyle = 'ledger'): string {
  const wideColumns = workspaceWidth === 'wide' || workspaceWidth === 'extra-wide';
  if (cardStyle === 'tarot') {
    // Tarot cards keep a playing-card shape: as many 14rem-wide cards as fit, whatever the preset.
    return TAROT_GRID;
  }
  return `grid gap-3 grid-cols-1 md:grid-cols-2 xl:grid-cols-3 ${
    wideColumns ? '2xl:grid-cols-5' : '2xl:grid-cols-4'
  }`;
}

const SORT_OPTIONS: { value: SortMode; label: string }[] = [
  { value: 'attention', label: 'Needs Attention' },
  { value: 'name', label: 'Name (A→Z)' },
  { value: 'name-desc', label: 'Name (Z→A)' },
  { value: 'status', label: 'Status Severity' },
  { value: 'uncommitted', label: 'Uncommitted Changes' },
  { value: 'behind', label: 'Behind Remote' },
  { value: 'manual', label: 'Manual (Drag & Drop)' },
];

function sortLabel(mode: SortMode): string {
  return SORT_OPTIONS.find(option => option.value === mode)?.label ?? '';
}

const SECTION_ICON = 'h-3.5 w-3.5 shrink-0';

function formatRelativeTime(isoString: string): string {
  const date = new Date(isoString);
  const now = new Date();
  const diffSec = Math.floor((now.getTime() - date.getTime()) / 1000);

  if (diffSec < 60) return 'just now';
  const diffMin = Math.floor(diffSec / 60);
  if (diffMin < 60) return `${diffMin}m ago`;
  const diffHr = Math.floor(diffMin / 60);
  if (diffHr < 24) return `${diffHr}h ago`;
  const diffDays = Math.floor(diffHr / 24);
  if (diffDays < 7) return `${diffDays}d ago`;
  return `${Math.floor(diffDays / 7)}w ago`;
}

function RepoGrid({ ws, which }: Readonly<{ ws: RepoWorkspace; which: 'pinned' | 'unpinned' }>) {
  const repos = which === 'pinned' ? ws.pinnedRepos : ws.unpinnedRepos;
  const { appearance } = useAppearance();
  const { cardStyle } = useSkin();
  const Card = cardStyle === 'tarot' ? RepoCardTarot : RepoCard;
  return (
    <div className={repoGridColumnsClass(appearance.workspaceWidth, cardStyle)}>
      {repos.map((repo, position) => {
        const originalIndex = ws.repositories.findIndex(r => r.id === repo.id);
        return (
          <Card
            key={repo.id}
            ordinal={position + 1}
            repo={repo}
            index={originalIndex}
            onAction={ws.handleRepoAction}
            moveRepo={ws.moveRepo}
            onDrop={ws.onDropRepo}
            isLoading={ws.loadingRepos.has(repo.id)}
            isPinned={ws.pinnedIds.has(repo.id)}
            isFrozen={ws.frozenIds.has(repo.id)}
            isDndEnabled={ws.sortMode === 'manual'}
            syncError={ws.syncErrors.get(repo.id)}
            prDisplayFields={ws.prDisplayFields}
            onPRLoaded={ws.handlePRLoaded}
          />
        );
      })}
    </div>
  );
}

const SCAN_LABEL = 'Scan for Repos';
const SCAN_TITLE = 'Scan all registered roots for new repos';
const FILTERS_LABEL = 'Filter by status';
const ALL_REPOSITORIES = 'All Repositories';
const ALL_FILTER = 'all';

/** The fleet-wide actions, shown in the panel header beside the title. */
function HeaderActions({ ws }: Readonly<{ ws: RepoWorkspace }>) {
  const syncing = ws.loadingRepos.size > 0;
  const scanning = ws.loadingRepos.has('scan');
  return (
    <TopbarActions>
      <button
        onClick={() => ws.handleGlobalAction('syncAll')}
        disabled={syncing}
        title="Sync all repos: fetch, rebase & push"
        className={TOOLBAR_PRIMARY}
      >
        {syncing ? <Loader2 className={`${TOOLBAR_ICON} animate-spin`} /> : <RotateCcw className={TOOLBAR_ICON} />}
        Sync All
      </button>
      <button
        onClick={() => ws.handleGlobalAction('scan')}
        disabled={scanning}
        title={SCAN_TITLE}
        aria-label={SCAN_LABEL}
        className={toolbarIconButton()}
      >
        {scanning ? <Loader2 className={`${TOOLBAR_ICON} animate-spin`} /> : <FolderPlus className={TOOLBAR_ICON} />}
      </button>
      <FleetMenu cantrips={ws.cantrips} onRunFleetCantrip={ws.handleRunFleetCantrip} compact />
    </TopbarActions>
  );
}

/** Filter and sort, as small icon buttons at the end of the first section line. */
function ViewControls({ ws }: Readonly<{ ws: RepoWorkspace }>) {
  const filtered = ws.statusFilter !== ALL_FILTER;
  const filterName = (ws.filterLabels as Record<string, string>)[ws.statusFilter] ?? ws.statusFilter;
  const filterTitle = filtered ? `${FILTERS_LABEL}: ${filterName}` : FILTERS_LABEL;
  return (
    <div className="flex shrink-0 items-center gap-1.5">
      <RefreshStatusLine ws={ws} />
      <button
        onClick={() => ws.setShowFilters(!ws.showFilters)}
        title={filterTitle}
        aria-label={FILTERS_LABEL}
        aria-expanded={ws.showFilters}
        className={sectionIconButton(ws.showFilters)}
      >
        <Filter className={SECTION_ICON} />
        {filtered && <span data-testid="filter-active-dot" className="absolute -right-1 -top-1 h-2 w-2 rounded-full bg-[var(--arc-accent-gold)]" />}
      </button>
      <SortMenu ws={ws} />
    </div>
  );
}

function SortMenu({ ws }: Readonly<{ ws: RepoWorkspace }>) {
  return (
    <div className="relative">
      <button
        onClick={() => ws.setShowSortMenu(!ws.showSortMenu)}
        title={`Sort: ${sortLabel(ws.sortMode)}`}
        aria-label="Sort repositories"
        aria-expanded={ws.showSortMenu}
        className={sectionIconButton(ws.showSortMenu)}
      >
        <ArrowUpDown className={SECTION_ICON} />
      </button>
      {ws.showSortMenu && (
        <div className="absolute right-0 top-full mt-2 w-56 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] shadow-2xl z-50 overflow-hidden">
          {SORT_OPTIONS.map(opt => (
            <button
              key={opt.value}
              onClick={() => { ws.setSortMode(opt.value); ws.setShowSortMenu(false); }}
              aria-pressed={ws.sortMode === opt.value}
              className={`w-full text-left px-4 py-2.5 text-sm transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] ${
                ws.sortMode === opt.value
                  ? BADGE_SKIN.cyan
                  : 'text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)]'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function StatusFilterBar({ ws }: Readonly<{ ws: RepoWorkspace }>) {
  if (!ws.showFilters) {
    return null;
  }
  return (
    <div className="mb-3 flex flex-wrap gap-2 p-2.5 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)]">
      {ws.filterOrder.map(key => (
        <button
          key={key}
          onClick={() => ws.setStatusFilter(key)}
          aria-pressed={ws.statusFilter === key}
          className={`px-3 py-1.5 rounded-sm text-sm border transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] ${
            ws.statusFilter === key
              ? 'bg-[var(--arc-accent-cyan)] text-[var(--arc-bg-deep)] border-[var(--arc-accent-cyan)]'
              : 'bg-[var(--arc-bg-alt)] text-[var(--arc-text-secondary)] border-[var(--arc-border)] hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)]'
          }`}
        >
          {ws.filterLabels[key]} ({ws.statusCounts[key]})
        </button>
      ))}
      {ws.statusFilter !== ALL_FILTER && (
        <button
          onClick={() => ws.setStatusFilter(ALL_FILTER)}
          className="flex items-center gap-1 px-3 py-1.5 rounded-sm text-sm bg-[var(--arc-accent-red)]/15 text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/25 transition-colors duration-[var(--arc-duration-instant)] ease-[var(--arc-ease-out)] border border-[var(--arc-accent-red)]/50"
        >
          <X className="w-3.5 h-3.5" />
          Clear
        </button>
      )}
    </div>
  );
}

function RefreshStatusLine({ ws }: Readonly<{ ws: RepoWorkspace }>) {
  if (!ws.refreshStatus?.enabled) {
    return null;
  }
  return (
    <p className="mr-1 whitespace-nowrap text-xs text-[var(--arc-text-tertiary)]">
      {ws.refreshStatus.lastRefreshed ? (
        <>
          Last refreshed: <span className="text-[var(--arc-accent-green)]" title={new Date(ws.refreshStatus.lastRefreshed).toLocaleString()}>{formatRelativeTime(ws.refreshStatus.lastRefreshed)}</span>
        </>
      ) : (
        <span>Awaiting first refresh</span>
      )}
      <span className="ml-1">(every {ws.refreshStatus.interval}m)</span>
    </p>
  );
}

const SECTION_TONE = {
  pinned: { icon: Pin, ink: 'text-[var(--arc-accent-gold)]', rule: 'border-[var(--arc-accent-gold)]/20', label: 'Pinned' },
  docs: { icon: BookOpen, ink: 'text-[var(--arc-accent-green)]', rule: 'border-[var(--arc-accent-green)]/20', label: 'Docs' },
  all: { icon: null, ink: 'text-[var(--arc-text-tertiary)]', rule: 'border-[var(--arc-border)]/50', label: ALL_REPOSITORIES },
} as const;

type SectionKind = keyof typeof SECTION_TONE;

/** A section divider: icon, name, a rule, and optionally the view controls at its end. */
function SectionHeader({ kind, children }: Readonly<{ kind: SectionKind; children?: ReactNode }>) {
  const tone = SECTION_TONE[kind];
  const Icon = tone.icon;
  return (
    <div className="mb-2 flex min-h-7 items-center gap-2">
      {Icon && <Icon className={`w-3.5 h-3.5 ${tone.ink}`} />}
      <h2 className={`text-sm font-medium ${tone.ink}`}>{tone.label}</h2>
      <div className={`flex-1 border-t ${tone.rule}`} />
      {children}
    </div>
  );
}

function RepoSections({ ws, hasPinned }: Readonly<{ ws: RepoWorkspace; hasPinned: boolean }>) {
  return (
    <>
      {hasPinned && (
        <div className="mb-6">
          <RepoGrid ws={ws} which="pinned" />
        </div>
      )}
      {ws.unpinnedRepos.length > 0 && (
        <>
          {hasPinned && <SectionHeader kind="all" />}
          <RepoGrid ws={ws} which="unpinned" />
        </>
      )}
    </>
  );
}

/**
 * Loading placeholder for the repository grid.
 *
 * A spinner centred in an empty panel tells the user nothing about what is
 * coming and guarantees the layout jumps once it lands. These cards mirror the
 * real card's rows (title, branch, pills, actions) at the configured density, so
 * the grid settles in place instead of snapping into existence.
 */
function RepoGridSkeleton({ count = 8 }: Readonly<{ count?: number }>) {
  const { appearance } = useAppearance();
  return (
    // <output> is the native element for role="status", so the role is left
    // implicit — spelling it out trips Sonar's S6819 (prefer native elements
    // over ARIA roles). The render test asserts getByRole('status') to keep the
    // mapping honest rather than trusting it silently.
    <output aria-label="Loading repositories" className={repoGridColumnsClass(appearance.workspaceWidth)}>
      {Array.from({ length: count }, (_, i) => (
        <div
          key={i}
          className="rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] p-[var(--arc-density-card-pad)]"
        >
          <div className="arc-skeleton h-4 w-2/5 mb-[var(--arc-density-card-gap)]" />
          <div className="arc-skeleton h-3 w-3/5 mb-[var(--arc-density-card-gap)]" />
          <div className="flex gap-1.5 mb-[var(--arc-density-card-gap)]">
            <div className="arc-skeleton h-4 w-16" />
            <div className="arc-skeleton h-4 w-20" />
          </div>
          <div className="flex gap-1.5">
            <div className="arc-skeleton h-6 w-8" />
            <div className="arc-skeleton h-6 w-8" />
            <div className="arc-skeleton h-6 w-8" />
          </div>
        </div>
      ))}
    </output>
  );
}

function RepoEmptyState({ ws }: Readonly<{ ws: RepoWorkspace }>) {
  return (
    <div className="text-center py-16 px-6 bg-[var(--arc-bg-surface)]/50 rounded-md border border-dashed border-[var(--arc-border)]">
      {ws.repositories.length === 0 ? (
        <>
          <p className="text-[var(--arc-text-primary)] mb-1">No repositories tracked yet</p>
          <p className="text-[var(--arc-text-tertiary)] text-sm mb-5 max-w-md mx-auto">
            Point Arcanum at a directory and it will walk it for git repositories — or run <code className="text-[var(--arc-accent-cyan)]">arc scan ~/Git</code> from a terminal.
          </p>
          <button
            onClick={() => ws.handleGlobalAction('scan')}
            disabled={ws.loadingRepos.has('scan')}
            className={`${TOOLBAR_PRIMARY} mx-auto`}
          >
            {ws.loadingRepos.has('scan') ? <Loader2 className={`${TOOLBAR_ICON} animate-spin`} /> : <FolderPlus className={TOOLBAR_ICON} />}
            {SCAN_LABEL}
          </button>
        </>
      ) : (
        <>
          <p className="text-[var(--arc-text-primary)] mb-1">No repositories match the current filters</p>
          <p className="text-[var(--arc-text-tertiary)] text-sm">
            {ws.repositories.length} tracked in total. Clear the status filter or search to see them all.
          </p>
        </>
      )}
    </div>
  );
}

/** What the header shows beside the title: how many are shown, and how many are pinned. */
export function repoCountSubtitle(shown: number, total: number, pinned: number): string {
  const counts = `${shown} of ${total}`;
  return pinned > 0 ? `${counts} · ${pinned} pinned` : counts;
}

function firstSectionKind(hasPinned: boolean, pinnedHasUserPins: boolean): SectionKind {
  if (!hasPinned) return 'all';
  return pinnedHasUserPins ? 'pinned' : 'docs';
}

/**
 * The Repositories destination. Sync All, Scan and Fleet sit in the panel
 * header beside the counts; filter and sort are icon buttons at the end of the
 * first section line, so no toolbar row stands between the header and the cards.
 * Search lives in the shell topbar; this view consumes the shared query.
 */
export function RepositoriesView({ ws }: Readonly<{ ws: RepoWorkspace }>) {
  const subtitle = repoCountSubtitle(ws.sortedAndFilteredRepos.length, ws.repositories.length, ws.pinnedIds.size);
  useTopbar(
    useMemo(
      () => ({
        subtitle,
        showSearch: true,
        searchPlaceholder: 'Search repositories…',
      }),
      [subtitle],
    ),
  );

  const hasPinned = !ws.loading && ws.pinnedRepos.length > 0;
  const pinnedHasUserPins = ws.pinnedRepos.some(r => ws.pinnedIds.has(r.id));

  return (
    <div className="w-full px-6 pb-6 pt-1">
      <HeaderActions ws={ws} />
      <SectionHeader kind={firstSectionKind(hasPinned, pinnedHasUserPins)}>
        <ViewControls ws={ws} />
      </SectionHeader>
      <StatusFilterBar ws={ws} />

      {ws.loading ? <RepoGridSkeleton /> : <RepoSections ws={ws} hasPinned={hasPinned} />}

      {!ws.loading && ws.sortedAndFilteredRepos.length === 0 && <RepoEmptyState ws={ws} />}
    </div>
  );
}
