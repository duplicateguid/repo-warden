import { useState } from 'react';
import { Loader2, Sparkles } from 'lucide-react';
import { toast } from 'sonner';
import { Switch } from '@loom/ui/switch';
import { api } from '../api/client';
import { accentAction } from '../lib/controls';
import { useAppearance } from '../context/AppearanceContext';
import { useRepoLabels } from '../context/RepoLabelsContext';
import { Surface } from '../skins/primitives/Surface';
import { SurfaceHeader } from '../skins/primitives/SurfaceHeader';
import { TILE_PANEL_CLASS } from './settingsPanelClasses';
import { searchable } from './settingsSearch';
import type { AppearanceSettings } from '../lib/fonts';

type SourceKey = 'labelCustom' | 'labelAi' | 'labelState';

const SOURCES: { key: SourceKey; step: string; title: string; note: string }[] = [
  { key: 'labelCustom', step: '1', title: 'Your own label', note: 'Typed in a repo\u2019s detail pane. Always wins when set.' },
  { key: 'labelAi', step: '2', title: 'AI suggestion', note: 'Written by the AI CLI chosen in General settings, on request, then saved.' },
  { key: 'labelState', step: '3', title: 'State title', note: 'The Still, The Unwritten and the rest, following git state. Needs no setup.' },
];

const SWITCH_SKIN = 'data-[state=checked]:bg-[var(--arc-accent-purple)] data-[state=unchecked]:bg-[var(--arc-border)]';

interface Progress {
  done: number;
  total: number;
}

function messageOf(err: unknown): string {
  return err instanceof Error ? err.message : 'Unknown error';
}

/** Runs suggestions one repo at a time; resolves with how many failed and the last error. */
async function suggestEach(ids: string[], suggest: (id: string) => Promise<unknown>, onStep: (done: number) => void) {
  let failed = 0;
  let lastError = '';
  for (const [i, id] of ids.entries()) {
    try {
      await suggest(id);
    } catch (err) {
      failed += 1;
      lastError = messageOf(err);
    }
    onStep(i + 1);
  }
  return { failed, lastError };
}

/**
 * The label chain for Tarot cards: one switch per source, in the order they
 * are tried, and a button that asks the AI CLI for every repo still without a
 * suggestion.
 */
export function CardLabelSettings() {
  const { appearance, setAppearance } = useAppearance();
  const { labels, suggest } = useRepoLabels();
  const [progress, setProgress] = useState<Progress | null>(null);

  const suggestMissing = async () => {
    setProgress({ done: 0, total: 0 });
    try {
      const repos = await api.listRepos();
      const ids = repos.map((r) => r.id).filter((id) => !labels[id]?.suggested);
      if (ids.length === 0) {
        toast.info('Every repository already has an AI suggestion.');
        return;
      }
      setProgress({ done: 0, total: ids.length });
      const { failed, lastError } = await suggestEach(ids, suggest, (done) => setProgress({ done, total: ids.length }));
      if (failed > 0) toast.error(`${failed} of ${ids.length} suggestions failed: ${lastError}`);
      else toast.success(`Suggested labels for ${ids.length} repositories.`);
    } catch (err) {
      toast.error(`Could not list repositories: ${messageOf(err)}`);
    } finally {
      setProgress(null);
    }
  };

  return (
    <Surface as="div" {...searchable()} className={`space-y-3 ${TILE_PANEL_CLASS}`}>
      <div className="space-y-0.5">
        <SurfaceHeader
          level={3}
          title={
            <span className="flex items-center gap-1.5">
              <Sparkles className="w-3.5 h-3.5 text-[var(--arc-accent-gold)]" />
              Card labels
            </span>
          }
        />
        <p className="text-xs text-[var(--arc-text-muted)]">The line under each name on a Tarot card. Sources are tried in this order and the first one with a text is shown. Switch all three off for no label.</p>
      </div>

      {SOURCES.map(({ key, step, title, note }) => (
        <div key={key} className="flex items-center justify-between gap-3">
          <div className="flex min-w-0 items-baseline gap-2">
            <span className="w-3 shrink-0 text-xs text-[var(--arc-text-muted)] tabular-nums">{step}</span>
            <div className="min-w-0">
              <p className="text-sm text-[var(--arc-text-secondary)]">{title}</p>
              <p className="text-xs text-[var(--arc-text-muted)]">{note}</p>
            </div>
          </div>
          <Switch
            aria-label={`Use ${title.toLowerCase()} for card labels`}
            checked={appearance[key]}
            onCheckedChange={(on) => setAppearance({ [key]: on } as Partial<AppearanceSettings>)}
            className={SWITCH_SKIN}
          />
        </div>
      ))}

      {appearance.labelAi && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--arc-border)]/50 pt-3">
          <p className="min-w-0 flex-1 text-xs text-[var(--arc-text-muted)]">
            Ask the AI CLI for every repository that has no suggestion yet, one at a time. Each one is a separate CLI run on your account.
          </p>
          <button type="button" disabled={progress !== null} onClick={() => void suggestMissing()} className={accentAction('purple', 'sm')}>
            {progress ? <Loader2 className="h-3 w-3 animate-spin" /> : <Sparkles className="h-3 w-3" />}
            {progress ? `Suggesting ${progress.done} of ${progress.total}` : 'Suggest missing labels'}
          </button>
        </div>
      )}
    </Surface>
  );
}
