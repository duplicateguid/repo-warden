/**
 * The address of the Familiars page. Its query parameters are the page's filter
 * state, so every link to the page is built here. All are optional, their order
 * does not matter, and an unknown value is ignored.
 */
import { WORKTREE_STATES, type InstructionFindingKind, type WorktreeState } from '../../api/client';
import { INSTRUCTION_KINDS } from '../instructions/kindMeta';
import { FAMILIAR_GROUPINGS, type FamiliarGroupBy } from './familiarRows';

export const FAMILIARS_PATH = '/familiars';

/** The page's tabs, in order, by their value in the address. */
export const FAMILIARS_TABS = ['sessions', 'instructions'] as const;
export type FamiliarsTab = (typeof FAMILIARS_TABS)[number];

export interface FamiliarsLinkFields {
  /** The open tab. `state` to `row` are the Sessions tab's, `kind` to `proposal` the Instructions tab's. */
  tab?: FamiliarsTab | null;
  /** Only worktrees in this state. */
  state?: WorktreeState | null;
  /** Only this repository, by id. */
  repo?: string | null;
  group?: FamiliarGroupBy | null;
  /** The search text. */
  q?: string | null;
  /** The selected row, by its id. */
  row?: string | null;
  /** Only findings of this kind. */
  kind?: InstructionFindingKind | null;
  /** The selected file or repository, by id. */
  sel?: string | null;
  /** The file open in the dialog, by id. */
  file?: string | null;
  /** Whether the files the active agent ignores are listed. */
  ignored?: boolean | null;
  /** The proposal open in the review dialog, by id. */
  proposal?: string | null;
}

export interface FamiliarsFilters {
  tab: FamiliarsTab;
  state: WorktreeState | null;
  repo: string | null;
  group: FamiliarGroupBy;
  q: string;
  row: string | null;
  kind: InstructionFindingKind | null;
  sel: string | null;
  file: string | null;
  ignored: boolean;
  proposal: string | null;
}

const DEFAULT_TAB: FamiliarsTab = 'sessions';
const DEFAULT_GROUP: FamiliarGroupBy = 'lineage';
/**
 * The grouping of a link that counts rows. Lineage would spread them over trees,
 * among the faded rows that started them; this lists them together.
 */
export const COUNTED_GROUP: FamiliarGroupBy = 'state';
const FIELDS = ['tab', 'state', 'repo', 'group', 'q', 'row', 'kind', 'sel', 'file', 'ignored', 'proposal'] as const;
/** How a switch that is on is written. */
const ON = '1';
/** The values that a link leaves out. */
const DEFAULTS: FamiliarsLinkFields = { tab: DEFAULT_TAB, group: DEFAULT_GROUP };

const oneOf = <T extends string>(values: ReadonlyArray<T>, value: string | null): T | null =>
  (values as ReadonlyArray<string | null>).includes(value) ? (value as T) : null;

export function parseFamiliarsParams(params: URLSearchParams): FamiliarsFilters {
  return {
    tab: oneOf(FAMILIARS_TABS, params.get('tab')) ?? DEFAULT_TAB,
    state: oneOf(WORKTREE_STATES, params.get('state')),
    repo: params.get('repo') || null,
    group: oneOf(FAMILIAR_GROUPINGS, params.get('group')) ?? DEFAULT_GROUP,
    q: params.get('q') ?? '',
    row: params.get('row') || null,
    kind: oneOf(INSTRUCTION_KINDS, params.get('kind')),
    sel: params.get('sel') || null,
    file: params.get('file') || null,
    ignored: params.get('ignored') === ON,
    proposal: params.get('proposal') || null,
  };
}

/**
 * A copy of `params` with the given fields set. A field that is empty, null or
 * the default is removed; a field that is not given is kept, as is any other
 * parameter.
 */
export function withFamiliarsParams(params: URLSearchParams, fields: FamiliarsLinkFields): URLSearchParams {
  const next = new URLSearchParams(params);
  for (const key of FIELDS) {
    const field = fields[key];
    if (field === undefined) continue;
    const value = field === true ? ON : field;
    if (!value || value === DEFAULTS[key]) next.delete(key);
    else next.set(key, value);
  }
  return next;
}

/** A link to the Familiars page with these filters. */
export function familiarsLink(fields: FamiliarsLinkFields = {}): string {
  const query = withFamiliarsParams(new URLSearchParams(), fields).toString();
  return query ? `${FAMILIARS_PATH}?${query}` : FAMILIARS_PATH;
}
