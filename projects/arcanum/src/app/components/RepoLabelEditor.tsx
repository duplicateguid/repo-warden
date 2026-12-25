import { useEffect, useState, type FormEvent } from 'react';
import { Loader2, Sparkles, X } from 'lucide-react';
import { toast } from 'sonner';
import { accentAction } from '../lib/controls';
import { EMPTY_LABEL, LABEL_MAX_LENGTH, resolveCardLabel, type LabelSource } from '../lib/repoLabel';
import { useAppearance } from '../context/AppearanceContext';
import { useRepoLabels } from '../context/RepoLabelsContext';

const HEADING = 'text-[10px] uppercase tracking-wider text-[var(--arc-text-muted)] font-medium';
const INPUT =
  'min-w-0 flex-1 rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-deep)] px-2.5 py-1 text-xs ' +
  'text-[var(--arc-text-primary)] placeholder:text-[var(--arc-text-muted)] focus:border-[var(--arc-accent-cyan)] focus:outline-none';
const QUIET_BUTTON =
  'inline-flex items-center gap-1 rounded-md border border-[var(--arc-border)] px-2 py-1 text-[11px] text-[var(--arc-text-secondary)] ' +
  'transition-colors hover:text-[var(--arc-text-primary)] disabled:cursor-not-allowed disabled:opacity-50';
const ICON = 'h-3 w-3';

const SOURCE_NOTE: Record<LabelSource, string> = {
  custom: 'your label',
  ai: 'the AI suggestion',
  state: 'the state title',
};

function messageOf(err: unknown): string {
  return err instanceof Error ? err.message : 'Unknown error';
}

/** What the card is showing right now, and which source supplied it. */
function ShowingNow({ text, source }: Readonly<{ text?: string; source?: LabelSource }>) {
  if (!text || !source) {
    return <p className="text-[11px] text-[var(--arc-text-muted)]">The card shows no label.</p>;
  }
  return (
    <p className="text-[11px] text-[var(--arc-text-muted)]">
      The card shows <i className="text-[var(--arc-text-secondary)]">{text}</i>, from {SOURCE_NOTE[source]}.
    </p>
  );
}

/**
 * Sets a repository's Tarot card label: a field for the user's own label, and
 * the AI suggestion with buttons to generate, regenerate or clear it.
 */
export function RepoLabelEditor({ repoId, repoName, stateTitle }: Readonly<{ repoId: string; repoName: string; stateTitle: string }>) {
  const { appearance } = useAppearance();
  const { labels, suggesting, update, suggest } = useRepoLabels();
  const label = labels[repoId] ?? EMPTY_LABEL;
  const [draft, setDraft] = useState(label.custom);
  const [saving, setSaving] = useState(false);
  const busy = suggesting.has(repoId);

  // Follow the stored label when it changes elsewhere or another repo is opened.
  useEffect(() => { setDraft(label.custom); }, [repoId, label.custom]);

  const shown = resolveCardLabel(label, stateTitle, { custom: appearance.labelCustom, ai: appearance.labelAi, state: appearance.labelState });
  const dirty = draft.trim() !== label.custom;

  const save = async (patch: { custom?: string; suggested?: string }) => {
    setSaving(true);
    try {
      await update(repoId, patch);
    } catch (err) {
      toast.error(`Could not save the label for ${repoName}: ${messageOf(err)}`);
    } finally {
      setSaving(false);
    }
  };

  const onSubmit = (e: FormEvent) => {
    e.preventDefault();
    void save({ custom: draft });
  };

  const onSuggest = () => {
    suggest(repoId).catch((err: unknown) => toast.error(`No suggestion for ${repoName}: ${messageOf(err)}`));
  };

  return (
    <div className="space-y-2">
      <span className={HEADING}>Card label</span>
      <form onSubmit={onSubmit} className="flex items-center gap-2">
        <input
          aria-label="Your label"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          maxLength={LABEL_MAX_LENGTH}
          placeholder="Type your own label"
          className={INPUT}
        />
        <button type="submit" disabled={!dirty || saving} className={accentAction('cyan', 'sm')}>Save</button>
        {label.custom && (
          <button type="button" disabled={saving} onClick={() => void save({ custom: '' })} className={QUIET_BUTTON} aria-label="Clear your label">
            <X className={ICON} /> Clear
          </button>
        )}
      </form>

      <div className="flex flex-wrap items-center gap-2 text-xs text-[var(--arc-text-secondary)]">
        <span className="min-w-0 flex-1 truncate">
          {label.suggested
            ? <>AI suggestion: <i className="text-[var(--arc-text-primary)]">{label.suggested}</i></>
            : 'No AI suggestion yet'}
        </span>
        <button type="button" disabled={busy} onClick={onSuggest} className={accentAction('purple', 'sm')}>
          {busy ? <Loader2 className={`${ICON} animate-spin`} /> : <Sparkles className={ICON} />}
          {label.suggested ? 'Suggest again' : 'Suggest'}
        </button>
        {label.suggested && (
          <button type="button" disabled={saving || busy} onClick={() => void save({ suggested: '' })} className={QUIET_BUTTON} aria-label="Clear the AI suggestion">
            <X className={ICON} /> Clear
          </button>
        )}
      </div>

      <ShowingNow text={shown?.text} source={shown?.source} />
    </div>
  );
}
