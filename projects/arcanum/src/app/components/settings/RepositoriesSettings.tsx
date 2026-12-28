import { useState, useCallback } from 'react';
import { Plus, X, FolderOpen, LoaderCircle } from 'lucide-react';
import { api, type AppConfig } from '../../api/client';
import { BLOCK_PANEL_CLASS } from '../settingsPanelClasses';
import { searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { toast } from 'sonner';
import { pluralize } from './settingsValues';
import { SettingsPanel } from './SettingsSections';
import type { SaveConfig, Setter } from './useSettingsConfig';
import { errorMessage } from '../../lib/errorMessage';

function invokeOnEnter(event: React.KeyboardEvent, action: () => void): void {
  if (event.key === 'Enter') action();
}

function renderScanRoots(config: AppConfig | null, onRemove: (root: string) => void): React.ReactNode {
  const roots = config?.scan_roots ?? [];
  if (roots.length === 0) {
    return <p className="text-sm text-[var(--arc-text-muted)] italic py-2">No scan roots configured</p>;
  }
  return (
    <div className="space-y-1.5">
      {roots.map((root) => (
        <div key={root} className="flex items-center justify-between px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)]/50 group">
          <span className="text-sm text-[var(--arc-text-primary)] font-mono truncate mr-3">{root}</span>
          <button
            onClick={() => onRemove(root)}
            className="p-1 rounded text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/10 opacity-0 group-hover:opacity-100 transition-all"
            title="Remove scan root"
          >
            <X className="w-3.5 h-3.5" />
          </button>
        </div>
      ))}
    </div>
  );
}

function getRepoName(repoPath: string): string {
  return repoPath.split('/').pop() || repoPath;
}

function renderTrackedRepos(config: AppConfig | null, onRemove: (path: string) => void): React.ReactNode {
  const repos = config?.repos ?? [];
  if (repos.length === 0) {
    return <p className="text-sm text-[var(--arc-text-muted)] italic py-2">No repositories tracked</p>;
  }
  return (
    <div className="space-y-1 flex-1 min-h-0 overflow-y-auto pr-1">
      {repos.map((repo) => {
        const repoPath = repo.path;
        return (
          <div key={repoPath} className="flex items-center justify-between px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)]/50 group">
            <div className="truncate mr-3">
              <span className="text-sm text-[var(--arc-text-primary)]">{getRepoName(repoPath)}</span>
              <span className="text-xs text-[var(--arc-text-muted)] ml-2 font-mono">{repoPath}</span>
            </div>
            <button
              onClick={() => onRemove(repoPath)}
              className="p-1 rounded text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/10 opacity-0 group-hover:opacity-100 transition-all shrink-0"
              title="Remove repository"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        );
      })}
    </div>
  );
}

function getRepositoryCount(config: AppConfig | null): number {
  return config?.repos?.length ?? 0;
}

/** The Repositories tab: scan roots and the tracked repositories. */
export function RepositoriesSettings({
  config,
  setConfig,
  saveConfig,
  onConfigChanged,
}: Readonly<{
  config: AppConfig | null;
  setConfig: Setter<AppConfig | null>;
  saveConfig: SaveConfig;
  onConfigChanged?: () => void;
}>) {
  const [newScanRoot, setNewScanRoot] = useState('');
  const [scanningRoot, setScanningRoot] = useState(false);

  // Mirrors `arc scan <path>`: registers the root on the backend AND scans it
  // for repos in the same request, instead of only persisting scan_roots
  // (which previously left newly-added roots unscanned until the next manual
  // "Scan Now" — the UI looked like it did nothing on a fresh install).
  const addScanRootAndScan = useCallback(async (root: string) => {
    setScanningRoot(true);
    try {
      const result = await api.scan(root);
      const refreshed = await api.getConfig();
      setConfig(refreshed);
      toast.success(`Scan root added — found ${result.found} ${pluralize(result.found, 'repo')} (${result.added} new)`);
      onConfigChanged?.();
    } catch (err) {
      toast.error(`Failed to add scan root: ${errorMessage(err)}`);
    } finally {
      setScanningRoot(false);
    }
  }, [onConfigChanged]);

  const handleAddScanRoot = () => {
    if (scanningRoot) return;
    const trimmed = newScanRoot.trim();
    if (!trimmed || !config) return;
    const existingRoots = config.scan_roots ?? [];
    if (existingRoots.includes(trimmed)) {
      toast.error('Scan root already exists');
      return;
    }
    setNewScanRoot('');
    void addScanRootAndScan(trimmed);
  };

  const handleRemoveScanRoot = (root: string) => {
    if (!config) return;
    const updated = (config.scan_roots ?? []).filter(r => r !== root);
    void saveConfig({ scan_roots: updated });
  };

  const handleRemoveRepo = (path: string) => {
    if (!config) return;
    const updated = config.repos.filter(r => r.path !== path);
    void saveConfig({ repos: updated });
  };

  return (
    <SettingsPanel id="repositories" className="px-6 py-5">
      {/* A column as tall as the tab, so the tracked list takes whatever
          height the scan roots leave instead of a fixed box. */}
      <div className="flex h-full flex-col gap-6">
      {/* Scan Roots */}
      <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-3 shrink-0`}>
        <label htmlFor="settings-new-scan-root" className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
          <FolderOpen className="w-4 h-4 text-[var(--arc-accent-blue)]" />
          Scan Roots
        </label>
        <p className="text-xs text-[var(--arc-text-muted)]">Directories to scan for git repositories</p>
        <div className="flex gap-2">
          <input
            id="settings-new-scan-root"
            type="text"
            value={newScanRoot}
            onChange={(e) => setNewScanRoot(e.target.value)}
            onKeyDown={(e) => invokeOnEnter(e, handleAddScanRoot)}
            placeholder="/home/user/projects"
            className="flex-1 px-3 py-2 rounded-md bg-[var(--arc-bg-surface)] border border-[var(--arc-border)] text-[var(--arc-text-primary)] placeholder-[var(--arc-text-muted)] focus:outline-none focus:border-[var(--arc-accent-blue)] focus:ring-1 focus:ring-[var(--arc-accent-blue)]/30 transition-colors text-sm"
          />
          <button
            onClick={handleAddScanRoot}
            disabled={!newScanRoot.trim() || scanningRoot}
            className="flex items-center gap-1.5 px-3 py-2 rounded-md bg-[var(--arc-accent-blue)]/15 text-[var(--arc-accent-blue)] hover:bg-[var(--arc-accent-blue)]/25 disabled:opacity-40 disabled:cursor-not-allowed transition-colors text-sm font-medium"
          >
            {scanningRoot ? <LoaderCircle className="w-4 h-4 animate-spin" /> : <Plus className="w-4 h-4" />}
            Add
          </button>
        </div>
        {renderScanRoots(config, handleRemoveScanRoot)}
      </Surface>

      {/* Tracked Repositories */}
      <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex flex-1 min-h-64 flex-col gap-3`}>
        <div className="flex items-center justify-between">
          <span className="flex items-center gap-2 text-sm font-medium text-[var(--arc-text-secondary)]">
            <FolderOpen className="w-4 h-4 text-[var(--arc-accent-blue)]" />
            Tracked Repositories
          </span>
          <span className="text-xs text-[var(--arc-text-muted)] font-mono">{getRepositoryCount(config)} repositories</span>
        </div>
        <p className="text-xs text-[var(--arc-text-muted)]">Repositories being monitored by Arcanum</p>
        {renderTrackedRepos(config, handleRemoveRepo)}
      </Surface>
      </div>
    </SettingsPanel>
  );
}
