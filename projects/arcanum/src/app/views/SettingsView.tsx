import { useMemo, useState } from 'react';
import { SettingsContent } from '../components/SettingsContent';
import { ReleaseNotesPane } from '../components/ReleaseNotesPane';
import type { AnimationLayers } from '../components/BackgroundAnimation';
import { useTopbar } from '../shell/ShellContext';

interface SettingsViewProps {
  animationEnabled: boolean;
  onAnimationToggle: (enabled: boolean) => void;
  animationLayers: AnimationLayers;
  onLayersChange: (layers: AnimationLayers) => void;
  onConfigChanged?: () => void;
  /** Current build version, threaded from AppInner to avoid a second useVersionCheck poll. */
  buildVersion?: string;
  /** Whether the optional clusters aspect is enabled; gates its settings. */
  clustersEnabled?: boolean;
}

/**
 * Settings destination: the former SettingsDialog rendered full-page in the
 * shell content area. The topbar title is published via shell meta so the rail
 * gear (a routed `/settings` NavLink) reads as the active destination.
 */
export function SettingsView({
  animationEnabled,
  onAnimationToggle,
  animationLayers,
  onLayersChange,
  onConfigChanged,
  buildVersion,
  clustersEnabled,
}: Readonly<SettingsViewProps>) {
  const { searchQuery } = useTopbar(
    useMemo(() => ({ title: 'Settings', showSearch: true, searchPlaceholder: 'Search settings…' }), []),
  );
  const [releaseNotesOpen, setReleaseNotesOpen] = useState(false);

  return (
    <div className="flex h-full min-h-0">
      <div className="flex flex-1 min-w-0 flex-col h-full min-h-0">
        <div className="flex-1 min-h-0 overflow-y-auto">
          <SettingsContent
            animationEnabled={animationEnabled}
            onAnimationToggle={onAnimationToggle}
            animationLayers={animationLayers}
            onLayersChange={onLayersChange}
            onConfigChanged={onConfigChanged}
            clustersEnabled={clustersEnabled}
            searchQuery={searchQuery}
          />
        </div>
        {buildVersion ? (
          <div className="shrink-0 border-t border-[var(--arc-border)]/50 px-4 py-2">
            <button
              type="button"
              onClick={() => setReleaseNotesOpen((open) => !open)}
              aria-expanded={releaseNotesOpen}
              className="font-mono text-xs text-[var(--arc-text-muted)] transition-colors hover:text-[var(--arc-accent-cyan)]"
            >
              v{buildVersion}
            </button>
          </div>
        ) : null}
      </div>
      {releaseNotesOpen && buildVersion ? (
        <ReleaseNotesPane version={buildVersion} onClose={() => setReleaseNotesOpen(false)} />
      ) : null}
    </div>
  );
}
