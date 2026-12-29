import { useState, useEffect, useCallback, useMemo } from 'react';
import { Zap, Loader2, Plus, Search } from 'lucide-react';
import { ScrollArea } from '@loom/ui/scroll-area';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, request, type Cantrip } from '../api/client';
import { SkinSlot } from '../skins/SkinSlot';
import { Surface } from '../skins/primitives/Surface';
import { LOADING } from './codexLoading';
import type { CantripGroup } from './codexTypes';
import { toast } from 'sonner';

type CantripFilter = 'all' | 'core' | 'user';

export function cantripFilterLabel(filter: CantripFilter, counts: { total: number; core: number; user: number }): string {
  if (filter === 'all') return `All (${counts.total})`;
  if (filter === 'core') return `Core (${counts.core})`;
  return `User (${counts.user})`;
}

export function CantripsTab({ onCantripsChanged }: Readonly<{ onCantripsChanged: () => void }>) {
  const [cantrips, setCantrips] = useState<Record<string, Cantrip>>({});
  const [loading, setLoading] = useState(true);
  const [adding, setAdding] = useState(false);
  const [newName, setNewName] = useState('');
  const [newRun, setNewRun] = useState('');
  const [newDesc, setNewDesc] = useState('');
  const [newScope, setNewScope] = useState('single');
  const [newGroup, setNewGroup] = useState('');
  const [confirmDialog, confirm] = useConfirmDialog();
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [filter, setFilter] = useState<CantripFilter>('all');

  const fetchCantrips = useCallback(async () => {
    try {
      const data = await api.getCantrips();
      setCantrips(data);
    } catch {
      toast.error('Failed to load cantrips');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { fetchCantrips(); }, [fetchCantrips]);

  const handleAdd = async () => {
    if (!newName.trim() || !newRun.trim()) return;
    if (/\s/.test(newName.trim())) {
      toast.error('Cantrip name must not contain spaces');
      return;
    }
    setSaving(true);
    try {
      await request('/cantrips/add', {
        method: 'POST',
        body: JSON.stringify({
          name: newName.trim(),
          run: newRun.trim(),
          description: newDesc.trim(),
          scope: newScope,
          group: newGroup.trim(),
        }),
      });
      toast.success(`Added cantrip "${newName}"`);
      setAdding(false);
      setNewName('');
      setNewRun('');
      setNewDesc('');
      setNewScope('single');
      setNewGroup('');
      onCantripsChanged();
      fetchCantrips();
    } catch {
      toast.error('Failed to add cantrip');
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (name: string) => {
    const ok = await confirm({
      title: 'Remove cantrip',
      description: `Remove cantrip "${name}"?`,
      confirmLabel: 'Remove',
      variant: 'destructive',
    });
    if (!ok) return;
    setDeleting(name);
    try {
      await request(`/cantrips/${name}`, { method: 'DELETE' });
      toast.success(`Removed "${name}"`);
      onCantripsChanged();
      fetchCantrips();
    } catch {
      toast.error(`Failed to remove "${name}"`);
    } finally {
      setDeleting(null);
    }
  };

  // Filter and search
  const filtered = useMemo(() => {
    const entries = Object.entries(cantrips);
    const q = search.toLowerCase();
    return entries.filter(([name, c]) => {
      if (filter === 'core' && !c.core) return false;
      if (filter === 'user' && c.core) return false;
      if (q) {
        return name.toLowerCase().includes(q) ||
          (c.description || '').toLowerCase().includes(q) ||
          (c.group || '').toLowerCase().includes(q) ||
          (c.ecosystem || '').toLowerCase().includes(q);
      }
      return true;
    });
  }, [cantrips, filter, search]);

  // Group filtered results
  const groups = useMemo<CantripGroup[]>(() => {
    const m = new Map<string, [string, Cantrip][]>();
    for (const [name, cantrip] of filtered) {
      const group = cantrip.group || 'General';
      if (!m.has(group)) m.set(group, []);
      m.get(group)!.push([name, cantrip]);
    }
    return Array.from(m, ([group, items]) => ({ group, items }));
  }, [filtered]);

  const counts = useMemo(() => {
    const entries = Object.values(cantrips);
    return {
      total: entries.length,
      core: entries.filter(c => c.core).length,
      user: entries.filter(c => !c.core).length,
    };
  }, [cantrips]);

  if (loading) {
    return (
      <div className="flex items-center justify-center h-full">
        <Loader2 className="w-5 h-5 animate-spin text-[var(--arc-text-muted)]" />
      </div>
    );
  }

  return (
    <>
    {confirmDialog}
    <div className="flex flex-col h-full">
      {/* Search + filters */}
      <div className="px-1 pb-2 space-y-2 shrink-0">
        <div className="relative">
          <Search className="absolute left-2 top-1/2 -translate-y-1/2 w-3.5 h-3.5 text-[var(--arc-text-muted)]" />
          <input
            value={search}
            onChange={e => setSearch(e.target.value)}
            placeholder="Search cantrips..."
            className="w-full bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded px-2 py-1.5 pl-7 text-xs text-[var(--arc-text-primary)] placeholder:text-[var(--arc-text-muted)] outline-none focus:border-[var(--arc-accent-cyan)]"
          />
        </div>
        <div className="flex items-center gap-1.5">
          {(['all', 'core', 'user'] as CantripFilter[]).map(f => (
            <button
              key={f}
              onClick={() => setFilter(f)}
              className={`px-2 py-0.5 rounded text-[10px] font-medium transition-colors ${
                filter === f
                  ? 'bg-[var(--arc-accent-cyan)]/20 text-[var(--arc-accent-cyan)]'
                  : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-alt)]'
              }`}
            >
              {cantripFilterLabel(f, counts)}
            </button>
          ))}
          <div className="flex-1" />
          {!adding && (
            <button
              onClick={() => setAdding(true)}
              className="flex items-center gap-1 px-2 py-0.5 rounded text-[10px] bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] hover:bg-[var(--arc-accent-cyan)]/25 transition-colors"
            >
              <Plus className="w-3 h-3" />
              Add
            </button>
          )}
        </div>
      </div>

      <ScrollArea className="flex-1 min-h-0">
        <div className="p-1">
          {/* Add form */}
          {adding && (
            <Surface as="div" className="rounded-md border-[var(--arc-accent-cyan)]/30 p-3 bg-[var(--arc-bg-alt)]/50 mb-3 space-y-2">
              <div className="grid grid-cols-2 gap-2">
                <input
                  value={newName}
                  onChange={e => setNewName(e.target.value)}
                  placeholder="Name"
                  className="bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded px-2 py-1 text-xs text-[var(--arc-text-primary)] placeholder:text-[var(--arc-text-muted)] outline-none focus:border-[var(--arc-accent-cyan)]"
                />
                <input
                  value={newGroup}
                  onChange={e => setNewGroup(e.target.value)}
                  placeholder="Group (optional)"
                  className="bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded px-2 py-1 text-xs text-[var(--arc-text-primary)] placeholder:text-[var(--arc-text-muted)] outline-none focus:border-[var(--arc-accent-cyan)]"
                />
              </div>
              <input
                value={newDesc}
                onChange={e => setNewDesc(e.target.value)}
                placeholder="Description"
                className="w-full bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded px-2 py-1 text-xs text-[var(--arc-text-primary)] placeholder:text-[var(--arc-text-muted)] outline-none focus:border-[var(--arc-accent-cyan)]"
              />
              <input
                value={newRun}
                onChange={e => setNewRun(e.target.value)}
                placeholder="Command (e.g., make lint)"
                className="w-full bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded px-2 py-1 text-xs text-[var(--arc-text-primary)] font-mono placeholder:text-[var(--arc-text-muted)] outline-none focus:border-[var(--arc-accent-cyan)]"
              />
              <div className="flex items-center gap-3">
                <label htmlFor="cantrip-scope" className="text-[10px] text-[var(--arc-text-muted)]">Scope:</label>
                <select
                  id="cantrip-scope"
                  value={newScope}
                  onChange={e => setNewScope(e.target.value)}
                  className="bg-[var(--arc-bg-deep)] border border-[var(--arc-border)] rounded px-2 py-0.5 text-xs text-[var(--arc-text-primary)] outline-none"
                >
                  <option value="single">Single repo</option>
                  <option value="all">All repos</option>
                </select>
              </div>
              <div className="flex gap-2">
                <button
                  onClick={handleAdd}
                  disabled={saving || !newName.trim() || !newRun.trim()}
                  className="flex items-center gap-1 px-3 py-1 rounded-sm bg-[var(--arc-accent-green)]/20 text-[var(--arc-accent-green)] hover:bg-[var(--arc-accent-green)]/30 text-xs disabled:opacity-50 transition-colors"
                >
                  {saving ? <Loader2 className="w-3 h-3 animate-spin" /> : <Plus className="w-3 h-3" />}
                  Save
                </button>
                <button
                  onClick={() => setAdding(false)}
                  className="px-3 py-1 rounded-sm text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] text-xs transition-colors"
                >
                  Cancel
                </button>
              </div>
            </Surface>
          )}

          {filtered.length === 0 && !adding && (
            <div className="text-center py-12 text-[var(--arc-text-muted)]">
              <Zap className="w-8 h-8 mx-auto mb-3 opacity-50" />
              {search ? (
                <p className="text-sm">No cantrips match &ldquo;{search}&rdquo;</p>
              ) : (
                <>
                  <p className="text-sm">No cantrips found.</p>
                  <p className="text-xs mt-1">Add a cantrip to create quick repo actions.</p>
                </>
              )}
            </div>
          )}

          {/* Grouped cantrip list */}
          <SkinSlot
            name="codexCatalog"
            fallback={LOADING}
            section="cantrips"
            groups={groups}
            deleting={deleting}
            onDelete={handleDelete}
          />
        </div>
      </ScrollArea>
    </div>
    </>
  );
}
