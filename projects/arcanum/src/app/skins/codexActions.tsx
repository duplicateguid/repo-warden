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
  /** Say the state in words beside the icon, in an outlined chip. */
  labelled?: boolean;
  onToggle: (name: string, enabled: boolean) => void;
  onRemove: (name: string) => void;
}

const ICON = 'w-3.5 h-3.5';
const CHIP = 'inline-flex items-center gap-1 rounded border border-current px-2 py-1 text-xs font-semibold leading-none';
const PLAIN = 'p-1.5 rounded-sm';
// A chip carries words, so it may not sit on a tint of its own colour: it dims instead.
const TOGGLE_HOVER = {
  chip: { on: 'hover:opacity-75', off: 'hover:opacity-75' },
  plain: { on: 'hover:bg-[var(--arc-accent-green)]/15', off: 'hover:bg-[var(--arc-border)]' },
};

/** Enable, disable and remove for a rune or an aspect. */
export function PluginActions({ name, enabled, locked, removable, busy, labelled, onToggle, onRemove }: Readonly<PluginActionsProps>) {
  const disabled = busy === name;
  const shape = labelled ? CHIP : PLAIN;
  const hover = labelled ? TOGGLE_HOVER.chip : TOGGLE_HOVER.plain;
  const tone = enabled ? `text-[var(--arc-accent-green)] ${hover.on}` : `text-[var(--arc-text-muted)] ${hover.off}`;
  return (
    <>
      {locked ? (
        <span className={`${shape} text-[var(--arc-accent-blue)]`} title="Always enabled">
          <Lock className={ICON} />
          {labelled && 'Always on'}
        </span>
      ) : (
        <button
          onClick={() => onToggle(name, !enabled)}
          disabled={disabled}
          className={`${shape} transition-[color,background-color,opacity] ${tone}`}
          title={enabled ? 'Disable' : 'Enable'}
        >
          {enabled ? <Power className={ICON} /> : <PowerOff className={ICON} />}
          {labelled && (enabled ? 'Enabled' : 'Disabled')}
        </button>
      )}
      {removable && <RemoveButton spacing="p-1.5" icon={ICON} disabled={disabled} onClick={() => onRemove(name)} />}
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
