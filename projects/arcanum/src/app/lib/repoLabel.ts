import type { RepoLabel } from '../api/client';

/** Where a Tarot card's label came from. */
export type LabelSource = 'custom' | 'ai' | 'state';

/** Which label sources are switched on. */
export interface LabelSources {
  custom: boolean;
  ai: boolean;
  state: boolean;
}

export interface ResolvedLabel {
  text: string;
  source: LabelSource;
}

export const EMPTY_LABEL: RepoLabel = { custom: '', suggested: '' };

/** The longest label the server keeps. */
export const LABEL_MAX_LENGTH = 40;

/**
 * Capitalise each word, as the state titles are ("The Still"). AI suggestions
 * saved before the server did this are lower case, so the card does it too.
 */
export function titleCase(text: string): string {
  return text.replaceAll(/(^|[\s-])(\p{Ll})/gu, (_, lead: string, letter: string) => lead + letter.toUpperCase());
}

/**
 * Pick the label a Tarot card shows. The chain is fixed: a label typed by the
 * user wins, then the AI suggestion, then the title that follows git state. A
 * source that is switched off, or has no text, is skipped. Null means the card
 * shows no label.
 */
export function resolveCardLabel(label: RepoLabel | undefined, stateTitle: string, sources: LabelSources): ResolvedLabel | null {
  const candidates: [LabelSource, boolean, string][] = [
    ['custom', sources.custom, label?.custom ?? ''],
    ['ai', sources.ai, label?.suggested ?? ''],
    ['state', sources.state, stateTitle],
  ];
  for (const [source, enabled, text] of candidates) {
    if (enabled && text.trim() !== '') return { text: source === 'ai' ? titleCase(text) : text, source };
  }
  return null;
}
