import { MoreVertical, Wand2 } from 'lucide-react';
import { useCantripPalette } from '../context/CantripPaletteContext';

interface CantripMenuProps {
  repoId: string;
  repoName: string;
  /** `dots` is the quiet three-dot trigger; `wand` is the gold wand used on Tarot cards. */
  trigger?: 'dots' | 'wand';
}

const TRIGGER_BASE = 'flex items-center justify-center w-6 h-6 shrink-0 rounded-sm transition-colors opacity-0 group-hover:opacity-100 focus-visible:opacity-100';
const TRIGGER_TONE = {
  dots: 'text-[var(--arc-text-tertiary)] hover:text-[var(--arc-text-primary)] hover:bg-[var(--arc-border)]/50',
  wand: 'text-[var(--arc-accent-gold)] hover:bg-[var(--arc-border)]/50',
};

/** The card's cantrip button: opens the palette already pointed at this repository. */
export function CantripMenu({ repoId, repoName, trigger = 'dots' }: Readonly<CantripMenuProps>) {
  const { openPalette } = useCantripPalette();
  return (
    <button
      type="button"
      onClick={() => openPalette(repoId)}
      className={`${TRIGGER_BASE} ${TRIGGER_TONE[trigger]}`}
      title="Cantrips (Ctrl+K)"
      aria-label={`Cantrips for ${repoName}`}
    >
      {trigger === 'wand' ? <Wand2 className="w-4 h-4" /> : <MoreVertical className="w-3.5 h-3.5" />}
    </button>
  );
}
