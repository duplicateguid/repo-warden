/** The data the Codex view hands to its presenters. */
import type { ReactNode } from 'react';
import type { Cantrip } from '../api/client';

export interface RuneInfo {
  name: string;
  version: string;
  shortDescription: string;
  enabled: boolean;
  locked?: boolean;
  author?: string;
  source?: { type: string; url?: string };
  subcommands?: string[];
}

export interface AspectInfo {
  name: string;
  version: string;
  shortDescription: string;
  enabled: boolean;
  type: string;
  author?: string;
  tabs?: { id: string; label: string }[];
  core?: boolean;
  locked?: boolean;
  bundled?: boolean;
}

/** The cantrips of one group, as `[name, cantrip]` pairs. */
export interface CantripGroup {
  group: string;
  items: [string, Cantrip][];
}

interface PluginHandlers {
  /** Name of the rune or aspect with an action in flight. */
  busy: string | null;
  onToggle: (name: string, enabled: boolean) => void;
  onRemove: (name: string) => void;
}

/**
 * What the Codex asks of its skin; `section` says which piece. `page` arranges
 * the three sections, already wired to their data, and owns the navigation
 * between them; the others list one section's contents.
 */
export type CodexCatalogProps =
  | { section: 'page'; runes: ReactNode; aspects: ReactNode; cantrips: ReactNode }
  | (PluginHandlers & { section: 'runes'; runes: RuneInfo[] })
  | (PluginHandlers & { section: 'aspects'; aspects: AspectInfo[] })
  | {
      section: 'cantrips';
      groups: CantripGroup[];
      /** Name of the cantrip being removed. */
      deleting: string | null;
      onDelete: (name: string) => void;
    };

/** The query parameter naming the aspect the Codex is opened at. */
export const CODEX_ASPECT_PARAM = 'aspect';
export const codexAspectLink = (name: string) => `/codex?${CODEX_ASPECT_PARAM}=${encodeURIComponent(name)}`;
/** The element id of an aspect's entry, which each skin sets. */
export const codexAspectId = (name: string) => `aspect-${name}`;
