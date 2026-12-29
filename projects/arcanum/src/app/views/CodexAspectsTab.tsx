import { useState, useEffect, useCallback } from 'react';
import { Palette } from 'lucide-react';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, request } from '../api/client';
import { SkinSlot } from '../skins/SkinSlot';
import { useSearchParams } from 'react-router';
import { LOADING } from './codexLoading';
import { CODEX_ASPECT_PARAM, codexAspectId, type AspectInfo } from './codexTypes';
import { toast } from 'sonner';

export function AspectsTab({ onChanged }: Readonly<{ onChanged?: () => void }>) {
  const [aspects, setAspects] = useState<AspectInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [actionLoading, setActionLoading] = useState<string | null>(null);
  const [confirmDialog, confirm] = useConfirmDialog();

  const fetchAspects = useCallback(async () => {
    try {
      const data = await api.listAspects();
      setAspects(data.aspects || []);
    } catch {
      toast.error('Failed to load aspects');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { fetchAspects(); }, [fetchAspects]);

  // A link to one aspect brings its entry into view once the list is there.
  const [searchParams] = useSearchParams();
  const linked = searchParams.get(CODEX_ASPECT_PARAM);
  useEffect(() => {
    if (linked && !loading) document.getElementById(codexAspectId(linked))?.scrollIntoView?.({ block: 'center' });
  }, [linked, loading]);

  const toggleEnabled = async (name: string, enabled: boolean) => {
    setActionLoading(name);
    try {
      await request(`/aspects/${name}/${enabled ? 'enable' : 'disable'}`, { method: 'POST' });
      await fetchAspects();
      // Enabling an aspect can add a dock destination (e.g. Clusters); refresh
      // plugin gating now rather than when the Codex is closed.
      onChanged?.();
      toast.success(`${name} ${enabled ? 'enabled' : 'disabled'}`);
    } catch {
      toast.error(`Failed to ${enabled ? 'enable' : 'disable'} ${name}`);
    } finally {
      setActionLoading(null);
    }
  };

  const removeAspect = async (name: string) => {
    const ok = await confirm({
      title: 'Remove aspect',
      description: `Remove aspect "${name}"?`,
      confirmLabel: 'Remove',
      variant: 'destructive',
    });
    if (!ok) return;
    setActionLoading(name);
    try {
      await request(`/aspects/${name}`, { method: 'DELETE' });
      await fetchAspects();
      toast.success(`Removed ${name}`);
    } catch {
      toast.error(`Failed to remove ${name}`);
    } finally {
      setActionLoading(null);
    }
  };

  if (loading) return LOADING;

  if (aspects.length === 0) {
    return (
      <div className="text-center py-12 text-[var(--arc-text-muted)]">
        <Palette className="w-8 h-8 mx-auto mb-3 opacity-50" />
        <p className="text-sm">No aspects installed yet.</p>
        <p className="text-xs mt-1">Install an aspect to add widgets and detail panes.</p>
        <p className="text-xs mt-2 text-[var(--arc-accent-cyan)]">arc aspect install &lt;source&gt;</p>
      </div>
    );
  }

  return (
    <>
    {confirmDialog}
    <SkinSlot
      name="codexCatalog"
      fallback={LOADING}
      section="aspects"
      aspects={aspects}
      busy={actionLoading}
      onToggle={toggleEnabled}
      onRemove={removeAspect}
    />
    </>
  );
}
