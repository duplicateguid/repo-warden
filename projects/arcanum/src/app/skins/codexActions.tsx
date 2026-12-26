/** The Codex's actions, shared so every skin offers the same ones. */
import { Loader2, Lock, Power, PowerOff, Trash2 } from 'lucide-react';

const REMOVE_LABEL = 'Remove';

interface RemoveButtonProps {
  spacing: string;
  icon: string;
  disabled: boolean;
  spinning?: boolean;
  onClick: () => void;
}

function RemoveButton({ spacing, icon, disabled, spinning, onClick }: Readonly<RemoveButtonProps>) {
  return (
    <button
      onClick={onClick}
      disabled={disabled}
      className={`${spacing} rounded-sm text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-red)] hover:bg-[var(--arc-accent-red)]/15 transition-colors`}
      title={REMOVE_LABEL}
    >
      {spinning ? <Loader2 className={`${icon} animate-spin`} /> : <Trash2 className={icon} />}
    </button>
  );
}

export interface PluginActionsProps {
  name: string;
  enabled: boolean;
  /** Always on: shown as a lock instead of the toggle. */
  locked?: boolean;
  removable: boolean;
  busy: string | null;
  onToggle: (name: string, enabled: boolean) => void;
  onRemove: (name: string) => void;
}

/** Enable, disable and remove for a rune or an aspect. */
export function PluginActions({ name, enabled, locked, removable, busy, onToggle, onRemove }: Readonly<PluginActionsProps>) {
  const disabled = busy === name;
  return (
    <>
      {locked ? (
        <span className="p-1.5 rounded-sm text-[var(--arc-accent-blue)]" title="Always enabled">
          <Lock className="w-3.5 h-3.5" />
        </span>
      ) : (
        <button
          onClick={() => onToggle(name, !enabled)}
          disabled={disabled}
          className={`p-1.5 rounded-sm transition-colors ${enabled ? 'text-[var(--arc-accent-green)] hover:bg-[var(--arc-accent-green)]/15' : 'text-[var(--arc-text-muted)] hover:bg-[var(--arc-border)]'}`}
          title={enabled ? 'Disable' : 'Enable'}
        >
          {enabled ? <Power className="w-3.5 h-3.5" /> : <PowerOff className="w-3.5 h-3.5" />}
        </button>
      )}
      {removable && <RemoveButton spacing="p-1.5" icon="w-3.5 h-3.5" disabled={disabled} onClick={() => onRemove(name)} />}
    </>
  );
}

export interface CantripRemoveProps {
  name: string;
  deleting: string | null;
  onDelete: (name: string) => void;
}

/** Remove for a user cantrip. */
export function CantripRemove({ name, deleting, onDelete }: Readonly<CantripRemoveProps>) {
  const busy = deleting === name;
  return <RemoveButton spacing="p-1 ml-2 shrink-0" icon="w-3 h-3" disabled={busy} spinning={busy} onClick={() => onDelete(name)} />;
}
