import { useCallback, useEffect, useMemo } from 'react';
import { useLocation, useNavigate, useParams, useSearchParams } from 'react-router';
import { ArrowLeft, GitBranch } from 'lucide-react';
import {
  RepoDetailContent,
  resolveAvailableTab,
  resolveDefaultTab,
  setLastActiveTab,
} from '../components/RepoDetailContent';
import type { Repository } from '../components/RepoCard';
import { TAB_PARAM } from '../lib/achievements';
import { isCurrentHistoryEntry, markCommandSent, wasCommandSent } from '../lib/sentCommands';
import { ACHIEVEMENTS_ASPECT, FAMILIARS_ASPECT, isAspectEnabled } from '../shell/destinations';
import { useTopbar } from '../shell/ShellContext';
import type { RepoWorkspace } from './useRepoWorkspace';
import type { FamiliarsState } from './useFamiliars';

/** Transient terminal command passed via router navigation state (kept out of the URL). */
interface TerminalCommandState {
  command?: string;
  key?: number;
}

/**
 * Resolves the tab to show for a repo from the `?tab=` query param, falling back
 * to the last-used tab. An unknown or unavailable tab collapses to overview.
 */
function computeActiveTab(repo: Repository, paramTab: string | null, achievementsEnabled: boolean): string {
  return paramTab
    ? resolveAvailableTab(paramTab, repo, achievementsEnabled)
    : resolveDefaultTab(repo, achievementsEnabled);
}

/** The Familiars state the detail page shows: null when the aspect is off, undefined while unknown. */
function familiarsFor(ws: RepoWorkspace, familiars: FamiliarsState): FamiliarsState | null | undefined {
  if (!ws.aspectsListed) return undefined;
  return isAspectEnabled(ws.installedPlugins, FAMILIARS_ASPECT) ? familiars : null;
}

function NotFoundPanel({ onBack }: Readonly<{ onBack: () => void }>) {
  return (
    <div className="flex-1 flex flex-col items-center justify-center gap-3 p-6 text-center">
      <GitBranch className="w-8 h-8 text-[var(--arc-text-muted)]" />
      <div className="text-sm text-[var(--arc-text-primary)] font-medium">Repository not found</div>
      <button
        onClick={onBack}
        className="flex items-center gap-1.5 px-3 py-1.5 rounded-sm text-[11px] font-medium bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)] transition-all border border-[var(--arc-border)]"
      >
        <ArrowLeft className="w-3.5 h-3.5" />
        Back to Repositories
      </button>
    </div>
  );
}

/**
 * Repo detail destination: the former right-side `RepoDetailPane` drawer rendered
 * full-page in the shell content area at `/repo/:repoId`. The active tab is driven
 * by the `?tab=` query param (deep-linkable), with a transient "run in terminal"
 * command passed via router navigation state so it stays out of the URL. Closing
 * is via the Back affordance, browser Back, or Escape — all return to `/`.
 */
export function RepoDetailView({ ws, familiars }: Readonly<{ ws: RepoWorkspace; familiars: FamiliarsState }>) {
  const { repoId } = useParams();
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams, setSearchParams] = useSearchParams();

  const repo = ws.repositories.find(r => r.id === repoId);

  const goBack = useCallback(() => navigate('/'), [navigate]);

  // Escape closes the detail view, mirroring the former drawer behavior.
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') goBack();
    };
    globalThis.addEventListener('keydown', onKeyDown);
    return () => globalThis.removeEventListener('keydown', onKeyDown);
  }, [goBack]);

  useTopbar(
    useMemo(
      () => ({ title: repo?.name ?? 'Repository', subtitle: repo?.branch, showSearch: false }),
      [repo?.name, repo?.branch],
    ),
  );

  const handleTabChange = useCallback(
    (tab: string) => {
      setLastActiveTab(tab);
      setSearchParams(prev => {
        const next = new URLSearchParams(prev);
        next.set(TAB_PARAM, tab);
        return next;
      }, { replace: true });
    },
    [setSearchParams],
  );

  // History state survives a reload, so a sent command is dropped from it, or
  // the reload would run it again. The URL stays as it is. If the user has left
  // meanwhile, replacing would bring them back, so the entry is only marked.
  const discardCommand = useCallback(() => {
    if (isCurrentHistoryEntry(location)) {
      void navigate(location, { replace: true, state: null });
    } else {
      markCommandSent(location);
    }
  }, [navigate, location]);

  if (!repo) {
    return (
      <div className="flex flex-col h-full min-h-0">
        <NotFoundPanel onBack={goBack} />
      </div>
    );
  }

  const achievementsEnabled = isAspectEnabled(ws.installedPlugins, ACHIEVEMENTS_ASPECT);
  const familiarsState = familiarsFor(ws, familiars);
  const activeTab = computeActiveTab(repo, searchParams.get(TAB_PARAM), achievementsEnabled);
  const terminalState = wasCommandSent(location) ? null : (location.state as TerminalCommandState | null);

  return (
    <div className="flex flex-col h-full min-h-0">
      <div className="flex items-center gap-2 px-4 py-3 border-b border-[var(--arc-border)]">
        <button
          onClick={goBack}
          title="Back to Repositories"
          className="text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] transition-colors shrink-0"
        >
          <ArrowLeft className="w-4 h-4" />
        </button>
        <GitBranch className="w-4 h-4 text-[var(--arc-accent-purple)] shrink-0" />
        <h2 className="text-[var(--arc-text-primary)] font-semibold text-sm truncate">{repo.name}</h2>
      </div>
      <RepoDetailContent
        repo={repo}
        activeTab={activeTab}
        onTabChange={handleTabChange}
        initialCommand={terminalState?.command}
        commandKey={terminalState?.key}
        onCommandSent={discardCommand}
        achievementsEnabled={achievementsEnabled}
        familiars={familiarsState}
        busy={ws.loadingRepos.has(repo.id)}
        onRepoAction={ws.handleRepoAction}
      />
    </div>
  );
}
