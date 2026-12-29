/**
 * The values of the Familiars contract that code reads when a module loads.
 * They are kept apart from `api/client` (which re-exports them), so a component
 * that only needs a state's order or an event's name does not need the client.
 * They mirror internal/familiar/types.go.
 */

/** Worktree states, most urgent first. */
export const WORKTREE_STATES = ['needs-you', 'active', 'resting', 'at-risk', 'parked', 'landed', 'orphaned'] as const;

export type WorktreeState = (typeof WORKTREE_STATES)[number];

/** Said before every prune: git removes what it ignores along with the worktree. */
export const PRUNE_IGNORED_FILES = 'Files git ignores in them, such as build output or a local .env, are deleted too.';

/** Silent live-refresh signal: sessions or worktree states changed. */
export const NOTIFICATION_FAMILIAR_CHANGED = 'familiar_changed';

/** Silent signal that the pull requests were fetched again; a row's PR may be new. */
export const NOTIFICATION_PR_REFRESH_COMPLETE = 'refresh.pr.complete';

/** The events after which sessions, worktree states or their pull requests may differ. */
export const FAMILIAR_LIVE_EVENTS = [NOTIFICATION_FAMILIAR_CHANGED, NOTIFICATION_PR_REFRESH_COMPLETE];
