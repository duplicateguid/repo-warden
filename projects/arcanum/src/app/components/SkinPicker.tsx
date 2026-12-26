import { useId } from 'react';
import { cn } from '@loom/utils';
import { SKINS, type SkinId } from '../skins/registry';
import type { CardStyle } from '../lib/fonts';
import { RepoSigil } from './RepoSigil';

const SAMPLE_NAME = 'arcanum';

/** A miniature of the tall framed card, on paper whatever skin is active. */
function TallSample() {
  return (
    <div className="arc-paper flex h-24 w-16 flex-col items-center gap-1.5 rounded-md p-1.5">
      <div className="arc-arch grid h-14 w-11 place-items-center">
        <RepoSigil name={SAMPLE_NAME} className="h-8 w-8 text-[var(--arc-accent-gold)]" />
      </div>
      <div className="h-1 w-8 rounded-full bg-[var(--arc-text-primary)]" />
    </div>
  );
}

/** A miniature of the wide card, in the theme's own colours even on paper. */
function WideSample() {
  return (
    <div className="flex h-24 w-32 flex-col justify-center gap-1.5 rounded-md border border-[var(--arc-border)] bg-[var(--arc-raw-bg-deep)] p-2">
      <div className="h-1.5 w-16 rounded-full bg-[var(--arc-raw-text-primary)]" />
      <div className="h-1 w-24 rounded-full bg-[var(--arc-raw-text-secondary)]/60" />
      <div className="flex gap-1">
        <div className="h-2 w-6 rounded-sm bg-[var(--arc-raw-accent-cyan)]/60" />
        <div className="h-2 w-6 rounded-sm bg-[var(--arc-raw-accent-green)]/60" />
      </div>
    </div>
  );
}

const SAMPLES: Record<CardStyle, () => React.ReactNode> = {
  ledger: WideSample,
  tarot: TallSample,
};

/** One sample card per skin; the pressed one is the chosen skin. */
export function SkinPicker({
  selected,
  onSelect,
  ariaLabel,
}: Readonly<{ selected: SkinId; onSelect: (id: SkinId) => void; ariaLabel: string }>) {
  const baseId = useId();
  return (
    <fieldset aria-label={ariaLabel} className="grid min-w-0 grid-cols-2 gap-3">
      {Object.values(SKINS).map(({ id, label, description, cardStyle }) => {
        const active = id === selected;
        const Sample = SAMPLES[cardStyle];
        const descriptionId = `${baseId}-${id}`;
        return (
          <button
            key={id}
            type="button"
            aria-label={label}
            aria-describedby={descriptionId}
            aria-pressed={active}
            onClick={() => onSelect(id)}
            className={cn(
              'flex flex-col items-center gap-2 rounded-lg border p-3 text-center transition-colors',
              active
                ? 'border-[var(--arc-accent-cyan)] ring-1 ring-[var(--arc-accent-cyan)]/40'
                : 'border-[var(--arc-border)]/50 hover:border-[var(--arc-border)]',
            )}
          >
            {/* A skin's paper rules apply under its own attribute, so each sample carries it. */}
            <span aria-hidden="true" data-skin={id} className="grid h-24 place-items-center">
              <Sample />
            </span>
            <span className="text-sm font-medium text-[var(--arc-text-primary)]">{label}</span>
            <span id={descriptionId} className="text-xs text-[var(--arc-text-muted)]">{description}</span>
          </button>
        );
      })}
    </fieldset>
  );
}
