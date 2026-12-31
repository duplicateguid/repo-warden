import { clusterApi } from './cluster';
import { editorApi } from './editor';
import { familiarsApi } from './familiars';
import { golemApi } from './golem';
import { instructionsApi } from './instructions';
import { jobsApi } from './jobs';
import { pluginsApi } from './plugins';
import { pullRequestsApi } from './pullRequests';
import { reposApi } from './repos';
import { securityApi } from './security';
import { sessionsApi } from './sessions';
import { settingsApi } from './settings';
import { usageApi } from './usage';

/** Every request the dashboard makes, one object per domain merged into one. */
export const api = {
  ...reposApi,
  ...editorApi,
  ...pullRequestsApi,
  ...familiarsApi,
  ...instructionsApi,
  ...jobsApi,
  ...securityApi,
  ...pluginsApi,
  ...settingsApi,
  ...golemApi,
  ...clusterApi,
  ...sessionsApi,
  ...usageApi,
};
