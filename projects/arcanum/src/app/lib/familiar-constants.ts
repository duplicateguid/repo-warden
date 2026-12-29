/**
 * The values of the Familiars contract that code reads when a module loads.
 * They are kept apart from `api/client` (which re-exports them), so a component
 * that only needs a state's order or an event's name does not need the client.
 * Those that Go declares are generated from it.
 */
import { NOTIFICATION_FAMILIAR_CHANGED, NOTIFICATION_PR_REFRESH_COMPLETE } from '../api/generated/familiarValues';

export { NOTIFICATION_FAMILIAR_CHANGED, NOTIFICATION_PR_REFRESH_COMPLETE, WORKTREE_STATES } from '../api/generated/familiarValues';
export type { WorktreeState } from '../api/generated/familiars';

/** Said before every prune: git removes what it ignores along with the worktree. */
export const PRUNE_IGNORED_FILES = 'Files git ignores in them, such as build output or a local .env, are deleted too.';

/** The events after which sessions, worktree states or their pull requests may differ. */
export const FAMILIAR_LIVE_EVENTS = [NOTIFICATION_FAMILIAR_CHANGED, NOTIFICATION_PR_REFRESH_COMPLETE];
