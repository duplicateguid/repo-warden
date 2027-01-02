/**
 * The skins of the dashboard. A skin is the overall look (surfaces, frames,
 * per-tab layouts); the colour theme (`lib/themes.ts`) is independent of it.
 *
 * A new skin is one entry here, one stylesheet and only the presenters it wants
 * to change: any slot it leaves out is filled by Ledger.
 */
import { lazy } from 'react';
import type { GlyphSet } from '../components/BackgroundAnimation';
import type { CardStyle, WorkspaceWidth } from '../lib/fonts';
import type { ThemeId } from '../lib/themes';
import { ledgerRepoGrid, tarotRepoGrid } from './repoGrid';
import type { Presenter, SkinSlots, SlotName } from './slots';

export type SkinId = 'ledger' | 'tarot';

export interface SkinDefinition {
  id: SkinId;
  /** Shown in Settings. */
  label: string;
  description: string;
  /** Which repository card the skin pairs with. */
  cardStyle: CardStyle;
  /** Classes of the repository grid, shaped to that card. */
  repoGrid: (workspaceWidth: WorkspaceWidth) => string;
  /** Whether the stylesheet puts panels on paper, with the theme's colours remapped to inks. */
  paperGround: boolean;
  /**
   * Whether the skin draws the pull request list its own way, so the
   * `pr_layout` and `pr_expanded_view` settings do not apply to it.
   */
  ownPullRequestList: boolean;
  /** Background glyphs drawn while that setting is `auto`. */
  glyphSet: GlyphSet;
  /** The colour theme the skin ships with; used only when no theme is stored. */
  defaultTheme: ThemeId;
  slots: Partial<SkinSlots>;
}

/** The fallback skin: it fills every slot. */
type CompleteSkin = SkinDefinition & { slots: SkinSlots };

const ledger: CompleteSkin = {
  id: 'ledger',
  label: 'Ledger',
  description: 'Ledger is the wide card on flat panels.',
  cardStyle: 'ledger',
  repoGrid: ledgerRepoGrid,
  paperGround: false,
  ownPullRequestList: false,
  glyphSet: 'classic',
  defaultTheme: 'tokyo-night',
  slots: {
    repoCard: lazy(() => import('../components/RepoCard').then((m) => ({ default: m.RepoCard }))),
    deckSummary: lazy(() => import('./ledger/DeckSummary').then((m) => ({ default: m.DeckSummary }))),
    pullRequestList: lazy(() => import('./ledger/PullRequestList').then((m) => ({ default: m.PullRequestList }))),
    familiarList: lazy(() => import('./ledger/FamiliarList').then((m) => ({ default: m.FamiliarList }))),
    familiarStateFilter: lazy(() => import('./ledger/FamiliarStateFilter').then((m) => ({ default: m.FamiliarStateFilter }))),
    instructionKindFilter: lazy(() => import('./ledger/InstructionKindFilter').then((m) => ({ default: m.InstructionKindFilter }))),
    jobFilter: lazy(() => import('./ledger/JobFilter').then((m) => ({ default: m.JobFilter }))),
    clusterOverview: lazy(() => import('../components/cluster/ClusterOverview').then((m) => ({ default: m.ClusterOverview }))),
    codexCatalog: lazy(() => import('./ledger/CodexCatalog').then((m) => ({ default: m.CodexCatalog }))),
    golemStats: lazy(() => import('./ledger/StatsBoard').then((m) => ({ default: m.StatsBoard }))),
    achievementList: lazy(() => import('./ledger/TrophyCase').then((m) => ({ default: m.TrophyCase }))),
    dock: lazy(() => import('../shell/Dock').then((m) => ({ default: m.Dock }))),
    secondaryRail: lazy(() => import('../shell/SecondaryRail').then((m) => ({ default: m.SecondaryRail }))),
  },
};

const tarot: SkinDefinition = {
  id: 'tarot',
  label: 'Tarot',
  description: "Tarot draws tall framed cards with a sigil generated from each repo's name.",
  cardStyle: 'tarot',
  repoGrid: tarotRepoGrid,
  paperGround: true,
  ownPullRequestList: true,
  glyphSet: 'arcane',
  defaultTheme: 'arcanum',
  slots: {
    repoCard: lazy(() => import('../components/RepoCardTarot').then((m) => ({ default: m.RepoCardTarot }))),
    deckSummary: lazy(() => import('./tarot/DeckSummary').then((m) => ({ default: m.DeckSummary }))),
    pullRequestList: lazy(() => import('./tarot/PullRequestList').then((m) => ({ default: m.PullRequestList }))),
    familiarList: lazy(() => import('./tarot/FamiliarList').then((m) => ({ default: m.FamiliarList }))),
    familiarStateFilter: lazy(() => import('./tarot/FamiliarStateFilter').then((m) => ({ default: m.FamiliarStateFilter }))),
    instructionKindFilter: lazy(() => import('./tarot/InstructionKindFilter').then((m) => ({ default: m.InstructionKindFilter }))),
    jobFilter: lazy(() => import('./tarot/JobFilter').then((m) => ({ default: m.JobFilter }))),
    clusterOverview: lazy(() => import('./tarot/ClusterOverview').then((m) => ({ default: m.ClusterOverview }))),
    codexCatalog: lazy(() => import('./tarot/CodexCatalog').then((m) => ({ default: m.CodexCatalog }))),
    golemStats: lazy(() => import('./tarot/StatsBoard').then((m) => ({ default: m.StatsBoard }))),
    dock: lazy(() => import('./tarot/Dock').then((m) => ({ default: m.Dock }))),
    secondaryRail: lazy(() => import('./tarot/SecondaryRail').then((m) => ({ default: m.SecondaryRail }))),
  },
};

export const SKINS: Record<SkinId, SkinDefinition> = { ledger, tarot };

/** The skin of anyone who has not chosen one. */
export const DEFAULT_SKIN_ID: SkinId = 'tarot';

export function isSkinId(value: unknown): value is SkinId {
  return typeof value === 'string' && Object.hasOwn(SKINS, value);
}

/** Resolve a skin, falling back to the default for unknown values. */
export function resolveSkin(value: string | undefined): SkinDefinition {
  return SKINS[isSkinId(value) ? value : DEFAULT_SKIN_ID];
}

/** The presenter for a slot under a skin, or Ledger's when the skin has none. */
export function resolveSlot<N extends SlotName>(skin: SkinDefinition, name: N): Presenter<N> {
  const own: Partial<SkinSlots> = skin.slots;
  const fallback: SkinSlots = ledger.slots;
  return own[name] ?? fallback[name];
}
