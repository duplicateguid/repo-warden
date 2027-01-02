/**
 * The named pieces of UI a skin may replace, with the props each one takes.
 *
 * A presenter receives data and callbacks and fetches nothing. To add a slot:
 * add one line to {@link SlotProps}, register the Ledger presenter in
 * `registry.ts` (the compiler insists, since Ledger is the fallback), and render
 * `<SkinSlot name="..." />` from the view.
 */
import type { ComponentProps, ComponentType, LazyExoticComponent } from 'react';
import type { ClusterOverviewProps } from '../components/cluster/ClusterOverview';
import type { StatsBoardProps } from '../components/GolemStatsPanel';
import type { RepoCardProps } from '../components/RepoCard';
import type { Dock } from '../shell/Dock';
import type { SecondaryRail } from '../shell/SecondaryRail';
import type { CodexCatalogProps } from '../views/codexTypes';
import type { FamiliarListProps, FamiliarStateFilterProps } from '../views/useFamiliars';
import type { InstructionKindFilterProps } from '../views/familiars/useInstructions';
import type { JobFilterProps } from '../components/jobs/jobFilterOptions';
import type { PullRequestListProps } from '../views/usePullRequests';
import type { AchievementListProps } from '../views/useAchievements';
import type { DeckSummaryProps } from './deckSummary';

export interface SlotProps {
  /** One repository on the Repositories grid. */
  repoCard: Readonly<RepoCardProps>;
  /** The summary after the last card of the Repositories grid. */
  deckSummary: Readonly<DeckSummaryProps>;
  /** The Pull Requests destination below the topbar. */
  pullRequestList: Readonly<PullRequestListProps>;
  /** The table of the Familiars destination, below its filter bar. */
  familiarList: Readonly<FamiliarListProps>;
  /** The state filter at the start of the Familiars filter bar. */
  familiarStateFilter: Readonly<FamiliarStateFilterProps>;
  /** The finding filter of the Familiars page's Instructions tab. */
  instructionKindFilter: Readonly<InstructionKindFilterProps>;
  /** The job filter of the Familiars page's Jobs tab. */
  jobFilter: Readonly<JobFilterProps>;
  /** The Overview pane of the Clusters destination. */
  clusterOverview: Readonly<ClusterOverviewProps>;
  /** The listing of one Codex section. */
  codexCatalog: Readonly<CodexCatalogProps>;
  /** The golem summary of one repository. */
  golemStats: Readonly<StatsBoardProps>;
  /** The list of the Achievements destination, below its repository and period. */
  achievementList: Readonly<AchievementListProps>;
  /** The primary navigation in the panel header. */
  dock: Readonly<ComponentProps<typeof Dock>>;
  /** The sub-section rail of a destination. */
  secondaryRail: Readonly<ComponentProps<typeof SecondaryRail>>;
}

export type SlotName = keyof SlotProps;

/** The lazily loaded component filling one slot. */
export type Presenter<N extends SlotName> = LazyExoticComponent<ComponentType<SlotProps[N]>>;

/** A presenter for every slot; a skin that is not the fallback registers a subset. */
export type SkinSlots = { [N in SlotName]: Presenter<N> };
