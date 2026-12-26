import { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import { Package, Zap, Palette, Loader2, Plus, Search } from 'lucide-react';
import { Tabs, TabsContent } from '@loom/ui/tabs';
import { ScrollArea } from '@loom/ui/scroll-area';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { api, request, type Cantrip } from '../api/client';
import { SkinSlot } from '../skins/SkinSlot';
import { Surface } from '../skins/primitives/Surface';
import type { AspectInfo, CantripGroup, RuneInfo } from './codexTypes';
import { useTopbar } from '../shell/ShellContext';
import type { SecondaryNavItem } from '../shell/SecondaryRail';
import { ShellRail } from '../shell/skinnedNav';
import { toast } from 'sonner';

interface CodexViewProps {
  /** Called when a cantrip is added/removed so the dashboard can refetch. */
  onCantripsChanged: () => void;
  /** Called when the view unmounts so plugin gating can refresh. */
  onPluginsChanged?: () => void;
}

const LOADING = (
  <div className="flex items-center justify-center py-12">
    <Loader2 className="w-5 h-5 animate-spin text-[var(--arc-accent-cyan)]" />
  </div>
);

// ─── Runes Tab ───

function RunesTab() {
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
    <ScrollArea className="h-[500px]">
      <SkinSlot
        name="codexCatalog"
        fallback={LOADING}
        section="runes"
        runes={runes}
        busy={actionLoading}
        onToggle={toggleEnabled}
        onRemove={removeRune}
      />
    </ScrollArea>
    </>
  );
}

// ─── Aspects Tab ───

function AspectsTab({ onChanged }: Readonly<{ onChanged?: () => void }>) {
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
    <ScrollArea className="h-[500px]">
      <SkinSlot
        name="codexCatalog"
        fallback={LOADING}
        section="aspects"
        aspects={aspects}
        busy={actionLoading}
        onToggle={toggleEnabled}
        onRemove={removeAspect}
      />
    </ScrollArea>
    </>
  );
}

// ─── Cantrips Tab ───

type CantripFilter = 'all' | 'core' | 'user';

export function cantripFilterLabel(filter: CantripFilter, counts: { total: number; core: number; user: number }): string {
  if (filter === 'all') return `All (${counts.total})`;
  if (filter === 'core') return `Core (${counts.core})`;
  return `User (${counts.user})`;
}

function CantripsTab({ onCantripsChanged }: Readonly<{ onCantripsChanged: () => void }>) {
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

// ─── Main CodexView ───

const sections: SecondaryNavItem[] = [
  { id: 'runes', label: 'Runes', icon: Package, accent: 'var(--arc-accent-cyan)' },
  { id: 'aspects', label: 'Aspects', icon: Palette, accent: 'var(--arc-accent-purple)' },
  { id: 'cantrips', label: 'Cantrips', icon: Zap, accent: 'var(--arc-accent-cyan)' },
];

/**
 * The Codex content (Runes / Aspects / Cantrips inner tab strip), extracted so it
 * can be rendered both standalone and nested inside the Settings destination's
 * Codex section. The `onPluginsChanged` refresh fires on unmount, mirroring the
 * old dialog-close behaviour.
 */
export function CodexPanel({ onCantripsChanged, onPluginsChanged }: Readonly<CodexViewProps>) {
  // Refresh plugin gating on unmount (mirrors the old dialog-close behavior).
  const pluginsChangedRef = useRef(onPluginsChanged);
  useEffect(() => { pluginsChangedRef.current = onPluginsChanged; }, [onPluginsChanged]);
  useEffect(() => () => { pluginsChangedRef.current?.(); }, []);

  return (
    <div className="flex flex-col h-full min-h-0 text-[var(--arc-text-primary)]">
      <Tabs defaultValue="runes" orientation="vertical" className="flex-1 flex flex-row min-h-0">
        <ShellRail items={sections} aria-label="Codex sections" />
        <TabsContent value="runes" className="flex-1 min-w-0 overflow-hidden mt-0 px-4 pt-3">
          <RunesTab />
        </TabsContent>
        <TabsContent value="aspects" className="flex-1 min-w-0 overflow-hidden mt-0 px-4 pt-3">
          <AspectsTab onChanged={onPluginsChanged} />
        </TabsContent>
        <TabsContent value="cantrips" className="flex-1 min-w-0 overflow-hidden mt-0 px-4 pt-3">
          <CantripsTab onCantripsChanged={onCantripsChanged} />
        </TabsContent>
      </Tabs>
    </div>
  );
}

export function CodexView({ onCantripsChanged, onPluginsChanged }: Readonly<CodexViewProps>) {
  useTopbar(useMemo(() => ({ showSearch: false }), []));
  return <CodexPanel onCantripsChanged={onCantripsChanged} onPluginsChanged={onPluginsChanged} />;
}
