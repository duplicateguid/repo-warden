// The API client's one import path. Requests live in one file per domain beside
// this one, and their types in types/<domain>.ts.

export { api } from './api';
export { SESSION_LIVE_CODE } from './familiars';
export { JOBS_UNAVAILABLE_CODE } from './generated/jobValues';
export { streamJobOutput, type JobOutputHandlers } from './jobs';
export { ApiError, reportUsage, request } from './request';
export { isSSEHeartbeat, parseSSEFrame } from './security';

export type * from './types/editor';
export type * from './types/familiars';
export type * from './types/golem';
export type * from './types/instructions';
export type * from './types/jobs';
export type * from './types/plugins';
export type * from './types/pullRequests';
export type * from './types/repos';
export type * from './types/security';
export type * from './types/sessions';
export type * from './types/settings';
export type * from './types/usage';

// The values read at module load live in lib/familiar-constants.
export { NOTIFICATION_FAMILIAR_CHANGED, WORKTREE_STATES, type WorktreeState } from '../lib/familiar-constants';

// Defined beside the category rules that file the type under its category.
export { NOTIFICATION_SESSION_WAITING, SESSION_WAITING_CATEGORY } from '../lib/notification-types';
