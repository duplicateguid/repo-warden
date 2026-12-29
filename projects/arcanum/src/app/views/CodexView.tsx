import { useEffect, useMemo, useRef } from 'react';
import { SkinSlot } from '../skins/SkinSlot';
import { useTopbar } from '../shell/ShellContext';
import { AspectsTab } from './CodexAspectsTab';
import { CantripsTab } from './CodexCantripsTab';
import { LOADING } from './codexLoading';
import { RunesTab } from './CodexRunesTab';

interface CodexViewProps {
  /** Called when a cantrip is added/removed so the dashboard can refetch. */
  onCantripsChanged: () => void;
  /** Called when the view unmounts so plugin gating can refresh. */
  onPluginsChanged?: () => void;
}

/**
 * The Codex content (Runes / Aspects / Cantrips inner tab strip), rendered both
 * standalone and inside the Settings destination's Codex section.
 * `onPluginsChanged` fires on unmount.
 */
export function CodexPanel({ onCantripsChanged, onPluginsChanged }: Readonly<CodexViewProps>) {
  // Refresh plugin gating on unmount.
  const pluginsChangedRef = useRef(onPluginsChanged);
  useEffect(() => { pluginsChangedRef.current = onPluginsChanged; }, [onPluginsChanged]);
  useEffect(() => () => { pluginsChangedRef.current?.(); }, []);

  return (
    <div className="flex flex-col h-full min-h-0 text-[var(--arc-text-primary)]">
      {/* The skin decides how the three sections are laid out and navigated. */}
      <SkinSlot
        name="codexCatalog"
        fallback={LOADING}
        section="page"
        runes={<RunesTab />}
        aspects={<AspectsTab onChanged={onPluginsChanged} />}
        cantrips={<CantripsTab onCantripsChanged={onCantripsChanged} />}
      />
    </div>
  );
}

export function CodexView({ onCantripsChanged, onPluginsChanged }: Readonly<CodexViewProps>) {
  useTopbar(useMemo(() => ({ showSearch: false }), []));
  return <CodexPanel onCantripsChanged={onCantripsChanged} onPluginsChanged={onPluginsChanged} />;
}
