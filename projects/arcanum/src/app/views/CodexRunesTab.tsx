import { useState, useEffect, useCallback } from 'react';
import { Package } from 'lucide-react';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, request } from '../api/client';
import { SkinSlot } from '../skins/SkinSlot';
import { LOADING } from './codexLoading';
import type { RuneInfo } from './codexTypes';
import { toast } from 'sonner';

export function RunesTab() {
  const [runes, setRunes] = useState<RuneInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [actionLoading, setActionLoading] = useState<string | null>(null);
  const [confirmDialog, confirm] = useConfirmDialog();

  const fetchRunes = useCallback(async () => {
    try {
      const data = await api.listRunes();
      setRunes(data.runes || []);
    } catch {
      toast.error('Failed to load runes');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { fetchRunes(); }, [fetchRunes]);

  const toggleEnabled = async (name: string, enabled: boolean) => {
    setActionLoading(name);
    try {
      await request(`/runes/${name}/${enabled ? 'enable' : 'disable'}`, { method: 'POST' });
      await fetchRunes();
      toast.success(`${name} ${enabled ? 'enabled' : 'disabled'}`);
    } catch {
      toast.error(`Failed to ${enabled ? 'enable' : 'disable'} ${name}`);
    } finally {
      setActionLoading(null);
    }
  };

  const removeRune = async (name: string) => {
    const ok = await confirm({
      title: 'Remove rune',
      description: `Remove rune "${name}"?`,
      confirmLabel: 'Remove',
      variant: 'destructive',
    });
    if (!ok) return;
    setActionLoading(name);
    try {
      await request(`/runes/${name}`, { method: 'DELETE' });
      await fetchRunes();
      toast.success(`Removed ${name}`);
    } catch {
      toast.error(`Failed to remove ${name}`);
    } finally {
      setActionLoading(null);
    }
  };

  if (loading) return LOADING;

  if (runes.length === 0) {
    return (
      <div className="text-center py-12 text-[var(--arc-text-muted)]">
        <Package className="w-8 h-8 mx-auto mb-3 opacity-50" />
        <p className="text-sm">No runes installed yet.</p>
        <p className="text-xs mt-1">Install your first rune to extend arc with new commands.</p>
        <p className="text-xs mt-2 text-[var(--arc-accent-cyan)]">arc rune install &lt;source&gt;</p>
      </div>
    );
  }

  return (
    <>
    {confirmDialog}
    <SkinSlot
      name="codexCatalog"
      fallback={LOADING}
      section="runes"
      runes={runes}
      busy={actionLoading}
      onToggle={toggleEnabled}
      onRemove={removeRune}
    />
    </>
  );
}
