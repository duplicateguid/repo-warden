import { lazy, Suspense, useEffect, useMemo, useRef } from 'react';
import { Route, Routes, useLocation } from 'react-router';
import { DndProvider } from 'react-dnd';
import { HTML5Backend } from 'react-dnd-html5-backend';
import { Toaster, toast } from 'sonner';
import { ErrorBoundary } from './components/ErrorBoundary';
import { AmendDialog } from './components/AmendDialog';
import { FleetPane } from './components/FleetPane';
import { BackgroundAnimation } from './components/BackgroundAnimation';
import { UpdateBanner } from './components/UpdateBanner';
import { api } from './api/client';
import { CantripPaletteProvider } from './context/CantripPaletteContext';
import { ACHIEVEMENTS_PATH } from './lib/achievements';
import { installErrorReporting, useTrackView } from './lib/usageTracking';
import { useTheme } from './context/ThemeContext';
import { useAppearance } from './context/AppearanceContext';
import { effectiveGlyphSet } from './lib/fonts';
import { useSkin } from './skins/useSkin';
import { useVersionCheck } from './hooks/useVersionCheck';
import { useAutoReloadOnUpdate } from './hooks/useAutoReloadOnUpdate';
import { useDeepLinkNavigation } from './hooks/useDeepLinkNavigation';
import { useEscapeToHome } from './hooks/useEscapeToHome';
import { ShellProvider, useShell } from './shell/ShellContext';
import { AppShell } from './shell/AppShell';
import { DocsServerProvider } from './context/DocsServerContext';
import { HeaderDocsStatus } from './components/DocsControls';
import { waitingSessions } from './components/familiar/sessionJobs';
import { JobsTray } from './components/jobs/JobsTray';
import {
  ACHIEVEMENTS_ASPECT,
  CLUSTERS_ASPECT,
  FAMILIARS_ASPECT,
  isAspectEnabled,
  type DestinationContext,
} from './shell/destinations';
import { useRepoWorkspace } from './views/useRepoWorkspace';
import { RepositoriesView } from './views/RepositoriesView';
import { useFamiliars } from './views/useFamiliars';

// Landing view stays eager: it is the first thing painted, so splitting it would
// only add a request waterfall before anything appears.
const loadRepoDetailView = () => import('./views/RepoDetailView');
const loadPullRequestsView = () => import('./views/PullRequestsView');
const loadFamiliarsView = () => import('./views/FamiliarsView');
const loadClustersView = () => import('./views/ClustersView');
const loadCodexView = () => import('./views/CodexView');
const loadStatsView = () => import('./views/StatsView');
const loadAchievementsView = () => import('./views/AchievementsView');
const loadSettingsView = () => import('./views/SettingsView');

/** Warmed once the app is idle, so the first navigation rarely shows the fallback. */
export const SPLIT_VIEW_LOADERS: ReadonlyArray<() => Promise<unknown>> = [
  loadRepoDetailView,
  loadPullRequestsView,
  loadFamiliarsView,
  loadClustersView,
  loadCodexView,
  loadSettingsView,
];

const RepoDetailView = lazy(() => loadRepoDetailView().then((m) => ({ default: m.RepoDetailView })));
const PullRequestsView = lazy(() => loadPullRequestsView().then((m) => ({ default: m.PullRequestsView })));
const FamiliarsView = lazy(() => loadFamiliarsView().then((m) => ({ default: m.FamiliarsView })));
const ClustersView = lazy(() => loadClustersView().then((m) => ({ default: m.ClustersView })));
const CodexView = lazy(() => loadCodexView().then((m) => ({ default: m.CodexView })));
const StatsView = lazy(() => loadStatsView().then((m) => ({ default: m.StatsView })));
const AchievementsView = lazy(() => loadAchievementsView().then((m) => ({ default: m.AchievementsView })));
const SettingsView = lazy(() => loadSettingsView().then((m) => ({ default: m.SettingsView })));

const PREFETCH_FALLBACK_DELAY_MS = 2_000;

/** Fetch the split view chunks in the background once the browser is idle. */
export function useIdlePrefetch(loaders: ReadonlyArray<() => Promise<unknown>>): void {
  useEffect(() => {
    const run = () => {
      for (const load of loaders) void load().catch(() => undefined);
    };
    if (typeof globalThis.requestIdleCallback === 'function') {
      const id = globalThis.requestIdleCallback(run, { timeout: PREFETCH_FALLBACK_DELAY_MS * 2 });
      return () => globalThis.cancelIdleCallback(id);
    }
    const timer = globalThis.setTimeout(run, PREFETCH_FALLBACK_DELAY_MS);
    return () => globalThis.clearTimeout(timer);
  }, [loaders]);
}

/**
 * Calls `onChange` when a setting changes from one known value to another. An
 * undefined value is one that is not known yet.
 */
export function useOnToggle(value: boolean | undefined, onChange: () => void): void {
  const previous = useRef(value);
  useEffect(() => {
    if (value === undefined) return;
    const changed = previous.current !== undefined && previous.current !== value;
    previous.current = value;
    if (changed) onChange();
  }, [value, onChange]);
}

/** Lightweight route fallback: no layout of its own, so it never shifts content. */
export function RouteFallback() {
  return (
    <output className="block p-6 text-sm text-[var(--arc-text-muted)] animate-pulse">
      Loading…
    </output>
  );
}

function AppInner() {
  const { theme } = useTheme();
  const { appearance } = useAppearance();
  const skin = useSkin();
  const { searchQuery } = useShell();
  const ws = useRepoWorkspace(searchQuery);
  const { buildVersion, isStale, serverVersion } = useVersionCheck();
  const location = useLocation();

  // Defer auto-reload while the settings or repo detail page is open or an action
  // is in flight.
  const onSettingsPage = location.pathname === '/settings';
  const onRepoDetail = location.pathname.startsWith('/repo/');
  useAutoReloadOnUpdate({ isStale, busy: ws.busy || onSettingsPage || onRepoDetail });
  useEscapeToHome();
  useTrackView(location.pathname);
  useEffect(() => installErrorReporting(), []);
  useIdlePrefetch(SPLIT_VIEW_LOADERS);
  // Performs deep-link requests raised from the notification provider, which is
  // mounted above the router and so cannot navigate for itself.
  useDeepLinkNavigation();

  const familiarsEnabled = isAspectEnabled(ws.installedPlugins, FAMILIARS_ASPECT);
  // The cards' worktree states are the server's, which follows the aspect. The
  // plugin list is empty until it has loaded.
  useOnToggle(ws.installedPlugins.length > 0 ? familiarsEnabled : undefined, ws.fetchRepos);
  // Loaded here because the dock needs to know whether the destination exists.
  const familiars = useFamiliars(familiarsEnabled);
  const waiting = useMemo(() => waitingSessions(familiars.data), [familiars.data]);
  const destinationContext: DestinationContext = {
    golemInUse: ws.repositories.some((repo) => repo.hasGolem),
    installedPlugins: ws.installedPlugins,
    familiarsAvailable: familiars.toolFound,
  };
  const clustersEnabled = isAspectEnabled(ws.installedPlugins, CLUSTERS_ASPECT);
  const achievementsEnabled = isAspectEnabled(ws.installedPlugins, ACHIEVEMENTS_ASPECT);

  return (
    <DndProvider backend={HTML5Backend}>
      <Toaster
        theme={theme.light ? 'light' : 'dark'}
        position="bottom-right"
        toastOptions={{
          classNames: {
            error: 'bg-[var(--arc-bg-deep)] border-[var(--arc-accent-red)]/40 text-[var(--arc-accent-red)]',
            success: 'bg-[var(--arc-bg-deep)] border-[var(--arc-accent-green)]/30',
            warning: 'bg-[var(--arc-bg-deep)] border-[var(--arc-accent-gold)]/30',
            info: 'bg-[var(--arc-bg-deep)] border-[var(--arc-accent-cyan)]/30',
            loading: 'bg-[var(--arc-bg-deep)] border-[var(--arc-accent-cyan)]/30',
          },
        }}
        closeButton
      />
      <UpdateBanner isStale={isStale} serverVersion={serverVersion} buildVersion={buildVersion} />

      {/* Ambient gradient + animation behind the shell chrome and content. */}
      <div className={`fixed inset-0 -z-10 bg-gradient-to-br from-[var(--arc-gradient-from)] via-[var(--arc-gradient-via)] to-[var(--arc-gradient-to)]${theme.light ? '' : ' dark'}`} />
      {ws.animationEnabled && (
        <BackgroundAnimation
          layers={ws.animationLayers}
          animBase={theme.animBase}
          animAccent={theme.animAccent}
          lightMode={theme.light}
          plugins={ws.installedPlugins}
          glyphSet={effectiveGlyphSet(appearance.backgroundGlyphs, skin.glyphSet)}
        />
      )}

      <DocsServerProvider>
      <CantripPaletteProvider
        repos={ws.repositories}
        cantrips={ws.cantrips}
        onRunInTerminal={ws.handleRunInTerminal}
        onRunFleet={ws.handleRunFleetCantrip}
        onRepoDeleted={ws.fetchRepos}
      >
      <AppShell
        destinationContext={destinationContext}
        onNotificationNavigate={ws.openDetailFromNotification}
        buildVersion={buildVersion}
        status={
          <>
            <HeaderDocsStatus />
            <JobsTray repos={ws.repositories} waiting={waiting} linked={familiarsEnabled} />
          </>
        }
        // The waiting sessions, from the one familiars load above.
        summons={familiars.data?.counts['needs-you']}
      >
        {/* One boundary serves every route: it recovers on navigation, and moving
            between healthy routes keeps the state it kept without it. */}
        <ErrorBoundary name="This view" scope="view" resetKey={location.pathname + location.search}>
          <Suspense fallback={<RouteFallback />}>
            <Routes>
              <Route index element={<RepositoriesView ws={ws} />} />
              <Route path="pull-requests" element={<PullRequestsView />} />
              {familiarsEnabled && <Route path="familiars" element={<FamiliarsView familiars={familiars} repos={ws.repositories} />} />}
              {clustersEnabled && <Route path="clusters" element={<ClustersView />} />}
              <Route
                path="codex"
                element={
                  <CodexView
                    onCantripsChanged={ws.fetchRepos}
                    onPluginsChanged={ws.fetchPlugins}
                  />
                }
              />
              <Route path="stats" element={<StatsView />} />
              {achievementsEnabled && <Route path={ACHIEVEMENTS_PATH} element={<AchievementsView repos={ws.repositories} />} />}
              <Route
                path="settings"
                element={
                  <SettingsView
                    animationEnabled={ws.animationEnabled}
                    onAnimationToggle={ws.handleAnimationToggle}
                    animationLayers={ws.animationLayers}
                    onLayersChange={ws.handleLayersChange}
                    onConfigChanged={ws.fetchRepos}
                    clustersEnabled={clustersEnabled}
                    buildVersion={buildVersion}
                  />
                }
              />
              <Route path="repo/:repoId" element={<RepoDetailView ws={ws} familiars={familiars} />} />
              <Route path="*" element={<RepositoriesView ws={ws} />} />
            </Routes>
          </Suspense>
        </ErrorBoundary>
      </AppShell>
      </CantripPaletteProvider>
      </DocsServerProvider>

      {/* Cross-cutting overlays, mounted regardless of the active destination. */}
      <FleetPane
        open={ws.fleetPaneOpen}
        onClose={() => ws.setFleetPaneOpen(false)}
        onResume={() => ws.setFleetPaneOpen(true)}
        pendingCommand={ws.fleetCommand}
        onCommandConsumed={() => ws.setFleetCommand(undefined)}
      />
      <AmendDialog
        open={ws.amendDialogOpen}
        onOpenChange={ws.setAmendDialogOpen}
        repo={ws.amendRepo}
        onSuccess={async () => {
          const amendRepo = ws.amendRepo;
          if (!amendRepo) return;
          const name = amendRepo.name;
          try {
            const updated = await api.getRepoStatus(amendRepo.id);
            ws.setRepositories(prev => prev.map(r => r.id === amendRepo.id ? updated : r));
            toast.success(`Amended & pushed ${name}`);
          } catch {
            toast.success(`Amended ${name}`);
          }
        }}
      />
    </DndProvider>
  );
}

export default function App() {
  return (
    <ShellProvider>
      <AppInner />
    </ShellProvider>
  );
}
