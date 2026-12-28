import { useState, useEffect, useRef, useCallback } from 'react';
import { LoaderCircle, Download } from 'lucide-react';
import { Switch } from '@loom/ui/switch';
import { Button } from '@loom/ui/button';
import { Label } from '@loom/ui/label';
import { api, type AppConfig } from '../../api/client';
import { BLOCK_PANEL_CLASS } from '../settingsPanelClasses';
import { searchGroup, searchable } from '../settingsSearch';
import { Surface } from '../../skins/primitives/Surface';
import { toast } from 'sonner';
import { isAutoReloadEnabled, setAutoReloadEnabled } from '../../hooks/useAutoReloadOnUpdate';
import { errorMessage } from '../../lib/errorMessage';

const SOFTWARE_UPDATES_TITLE = 'Software Updates';

/** How long the "Updated" message stays readable before the first version check. */
const RELOAD_DELAY_MS = 2000;
const RELOAD_RETRY_MS = 1000;
/** About a minute of waiting for the restarted server before reloading regardless. */
const RELOAD_MAX_CHECKS = 60;

function withoutVersionPrefix(version: string): string {
  return version.trim().replace(/^v/, '');
}

/** Whether the server answering now runs `version`; false while it is restarting. */
async function serverRunsVersion(version: string): Promise<boolean> {
  try {
    const { version: running } = await api.getVersion();
    return withoutVersionPrefix(running) === withoutVersionPrefix(version);
  } catch {
    return false;
  }
}

export function UpdatesSettings({
  config,
  onSaveConfig,
}: Readonly<{
  config: AppConfig | null;
  onSaveConfig: (partial: Partial<AppConfig>, options?: { showToast?: boolean }) => Promise<AppConfig | null>;
}>) {
  const [autoUpdate, setAutoUpdate] = useState(config?.auto_update !== false);
  const [autoReload, setAutoReload] = useState(isAutoReloadEnabled);
  const [updating, setUpdating] = useState(false);
  const [updateResult, setUpdateResult] = useState<string | null>(null);

  useEffect(() => {
    setAutoUpdate(config?.auto_update !== false);
  }, [config]);

  const handleAutoReloadToggle = (enabled: boolean) => {
    setAutoReload(enabled);
    setAutoReloadEnabled(enabled);
  };

  const handleAutoUpdateToggle = async (enabled: boolean) => {
    const previousValue = autoUpdate;
    setAutoUpdate(enabled);
    const updated = await onSaveConfig({ auto_update: enabled });
    if (!updated) {
      setAutoUpdate(previousValue);
    }
  };

  // The reload is deferred so the success message is readable, which means the timer
  // can outlive the component (navigating away, or a test unmounting). Left dangling it
  // fires into a torn-down document; under jsdom that surfaces as an unhandled
  // "Not implemented: navigation" attributed to whichever suite happens to be running.
  //
  // `handleForceUpdate` is re-entrant — its `finally` re-enables the button while this
  // timer is still pending — so scheduling must also clear any timer already in flight.
  // Tracking only the most recent one would strand its predecessor past unmount.
  const reloadTimer = useRef<ReturnType<typeof setTimeout> | null>(null);
  // Bumped whenever the pending reload is cancelled, so a version check that is
  // still in flight cannot schedule another timer afterwards.
  const reloadGeneration = useRef(0);
  const clearReloadTimer = useCallback(() => {
    reloadGeneration.current += 1;
    if (reloadTimer.current !== null) {
      clearTimeout(reloadTimer.current);
      reloadTimer.current = null;
    }
  }, []);
  useEffect(() => clearReloadTimer, [clearReloadTimer]);

  // The server keeps serving the old interface until it has restarted on the new
  // binary, so the reload waits until it reports the new version, or gives up
  // waiting and reloads anyway.
  const scheduleReload = useCallback((version: string) => {
    clearReloadTimer();
    const generation = reloadGeneration.current;
    const check = async (attempt: number) => {
      const ready = await serverRunsVersion(version);
      if (generation !== reloadGeneration.current) return;
      if (ready || attempt >= RELOAD_MAX_CHECKS) {
        globalThis.location.reload();
        return;
      }
      reloadTimer.current = setTimeout(() => void check(attempt + 1), RELOAD_RETRY_MS);
    };
    reloadTimer.current = setTimeout(() => void check(1), RELOAD_DELAY_MS);
  }, [clearReloadTimer]);

  const handleForceUpdate = async () => {
    setUpdating(true);
    setUpdateResult(null);

    try {
      const result = await api.forceUpdate();
      if (result.status === 'updated') {
        setUpdateResult(`Updated to ${result.version}. Reloading...`);
        toast.success(`Updated to ${result.version}`);
        scheduleReload(result.version);
      } else {
        setUpdateResult('Already up to date.');
        toast.info('Already up to date');
      }
    } catch (err) {
      const message = errorMessage(err, 'Update failed');
      setUpdateResult(message);
      toast.error(message);
    } finally {
      setUpdating(false);
    }
  };

  return (
    <div {...searchGroup(SOFTWARE_UPDATES_TITLE)} className="space-y-6">
      <div className="space-y-1">
        <h3 className="text-sm font-medium text-[var(--arc-text-primary)]">{SOFTWARE_UPDATES_TITLE}</h3>
        <p className="text-xs text-[var(--arc-text-muted)]">Configure how Arcanum checks for and applies updates.</p>
      </div>

      <div className="space-y-4">
        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between`}>
          <div>
            <Label className="text-sm text-[var(--arc-text-primary)]">Auto-update</Label>
            <p className="text-xs text-[var(--arc-text-muted)]">Automatically check for and install updates</p>
          </div>
          <Switch checked={autoUpdate} onCheckedChange={handleAutoUpdateToggle} />
        </Surface>

        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between`}>
          <div>
            <Label className="text-sm text-[var(--arc-text-primary)]">Auto-reload after update</Label>
            <p className="text-xs text-[var(--arc-text-muted)]">Reload the dashboard automatically when a safe moment allows, instead of prompting</p>
          </div>
          <Switch checked={autoReload} onCheckedChange={handleAutoReloadToggle} />
        </Surface>

        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} flex items-center justify-between`}>
          <div>
            <Label className="text-sm text-[var(--arc-text-primary)]">Check frequency</Label>
            <p className="text-xs text-[var(--arc-text-muted)]">How often the daemon checks for new versions</p>
          </div>
          <span className="text-sm text-[var(--arc-text-secondary)]">Every 24 hours</span>
        </Surface>

        <Surface as="div" {...searchable()} className={`${BLOCK_PANEL_CLASS} space-y-2`}>
          <div className="flex items-center justify-between gap-4">
            <div>
              <Label className="text-sm text-[var(--arc-text-primary)]">Manual update</Label>
              <p className="text-xs text-[var(--arc-text-muted)]">Check for updates and install immediately</p>
            </div>
            <Button
              onClick={handleForceUpdate}
              disabled={updating}
              className="border border-[var(--arc-border)] bg-[var(--arc-bg-surface)] text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)]"
            >
              {updating ? <LoaderCircle className="w-4 h-4 animate-spin mr-1.5" /> : <Download className="w-4 h-4 mr-1.5" />}
              {updating ? 'Checking...' : 'Check for Updates'}
            </Button>
          </div>
          {updateResult && (
            <p className="text-xs text-[var(--arc-text-muted)]">{updateResult}</p>
          )}
        </Surface>
      </div>
    </div>
  );
}
