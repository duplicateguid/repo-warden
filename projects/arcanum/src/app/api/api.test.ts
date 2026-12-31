import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from './api';
import { encodedRepoId, expectLastFetch, jsonPayload, mockJsonResponse, repoId, stubFetch } from './clientFixture';
import type { GolemClustersResponse } from './types/golem';

type ApiCallCase = {
  name: string;
  call: () => Promise<unknown>;
  expectedPath: string;
  expectedMethod?: string;
  expectedBody?: unknown;
};

function requestCases(): ApiCallCase[] {
  const prs = [{ number: 7, repo: 'owner/repo' }];

  return [
    { name: 'listRepos', call: () => api.listRepos(), expectedPath: '/repos' },
    { name: 'deleteRepo', call: () => api.deleteRepo(repoId), expectedPath: `/repos/${encodedRepoId}`, expectedMethod: 'DELETE' },
    { name: 'getRepoStatus', call: () => api.getRepoStatus(repoId), expectedPath: `/repos/${encodedRepoId}/status` },
    { name: 'pullRepo', call: () => api.pullRepo(repoId), expectedPath: `/repos/${encodedRepoId}/pull`, expectedMethod: 'POST' },
    { name: 'switchToSSH', call: () => api.switchToSSH(repoId), expectedPath: `/repos/${encodedRepoId}/switch-to-ssh`, expectedMethod: 'POST' },
    { name: 'listWorktrees', call: () => api.listWorktrees(repoId), expectedPath: `/repos/${encodedRepoId}/worktrees` },
    { name: 'removeWorktree', call: () => api.removeWorktree(repoId, '/worktree', true), expectedPath: `/repos/${encodedRepoId}/worktrees`, expectedMethod: 'DELETE', expectedBody: { path: '/worktree', force: true } },
    { name: 'pruneWorktrees', call: () => api.pruneWorktrees(repoId), expectedPath: `/repos/${encodedRepoId}/worktrees/prune`, expectedMethod: 'POST' },
    { name: 'pruneWorktrees with parked', call: () => api.pruneWorktrees(repoId, { includeParked: true }), expectedPath: `/repos/${encodedRepoId}/worktrees/prune`, expectedMethod: 'POST', expectedBody: { includeParked: true } },
    { name: 'scan with path', call: () => api.scan('/repos'), expectedPath: '/scan', expectedMethod: 'POST', expectedBody: { path: '/repos' } },
    { name: 'scan without path', call: () => api.scan(), expectedPath: '/scan', expectedMethod: 'POST', expectedBody: {} },
    { name: 'getConfig', call: () => api.getConfig(), expectedPath: '/config' },
    { name: 'updateConfig', call: () => api.updateConfig({ scan_roots: ['/repos'] }), expectedPath: '/config', expectedMethod: 'PUT', expectedBody: { scan_roots: ['/repos'] } },
    { name: 'updateConfig with copilot section', call: () => api.updateConfig({ copilot: { model: 'claude-opus-5' } }), expectedPath: '/config', expectedMethod: 'PUT', expectedBody: { copilot: { model: 'claude-opus-5' } } },
    { name: 'getCopilotModels', call: () => api.getCopilotModels(), expectedPath: '/copilot/models' },
    { name: 'getChangelog with tag', call: () => api.getChangelog('v1.0.0 beta'), expectedPath: '/version/changelog?tag=v1.0.0%20beta' },
    { name: 'getChangelog without tag', call: () => api.getChangelog(), expectedPath: '/version/changelog' },
    { name: 'forceUpdate', call: () => api.forceUpdate(), expectedPath: '/update', expectedMethod: 'POST' },
    { name: 'getRefreshStatus', call: () => api.getRefreshStatus(), expectedPath: '/refresh-status' },
    { name: 'openTerminal', call: () => api.openTerminal(repoId), expectedPath: `/repos/${encodedRepoId}/terminal`, expectedMethod: 'POST' },
    { name: 'openWorktreeInEditor', call: () => api.openWorktreeInEditor(repoId, '/elsewhere/wt'), expectedPath: `/repos/${encodedRepoId}/worktrees/open-in-editor`, expectedMethod: 'POST', expectedBody: { path: '/elsewhere/wt' } },
    { name: 'openRepoInEditor', call: () => api.openRepoInEditor(repoId), expectedPath: `/repos/${encodedRepoId}/open-in-editor`, expectedMethod: 'POST' },
    { name: 'openRepoInEditor on a path', call: () => api.openRepoInEditor(repoId, 'src/a.ts'), expectedPath: `/repos/${encodedRepoId}/open-in-editor`, expectedMethod: 'POST', expectedBody: { path: 'src/a.ts' } },
    { name: 'openTerminal in a worktree', call: () => api.openTerminal(repoId, '/worktree'), expectedPath: `/repos/${encodedRepoId}/terminal`, expectedMethod: 'POST', expectedBody: { path: '/worktree' } },
    { name: 'listFamiliars', call: () => api.listFamiliars(), expectedPath: '/familiars' },
    { name: 'refreshFamiliars', call: () => api.refreshFamiliars(), expectedPath: '/familiars/refresh', expectedMethod: 'POST' },
    { name: 'resumeSession', call: () => api.resumeSession('session/one'), expectedPath: '/familiars/session%2Fone/resume', expectedMethod: 'POST' },
    { name: 'getLastCommit', call: () => api.getLastCommit(repoId), expectedPath: `/repos/${encodedRepoId}/last-commit` },
    { name: 'amendRepo explicit', call: () => api.amendRepo(repoId, { push: false, message: 'fix' }), expectedPath: `/repos/${encodedRepoId}/amend`, expectedMethod: 'POST', expectedBody: { push: false, message: 'fix' } },
    { name: 'amendRepo defaults', call: () => api.amendRepo(repoId), expectedPath: `/repos/${encodedRepoId}/amend`, expectedMethod: 'POST', expectedBody: { push: true, message: '' } },
    { name: 'getRepoPR with branch', call: () => api.getRepoPR(repoId, 'feature/x'), expectedPath: `/repos/${encodedRepoId}/pr?branch=feature%2Fx` },
    { name: 'getRepoPR without branch', call: () => api.getRepoPR(repoId), expectedPath: `/repos/${encodedRepoId}/pr` },
    { name: 'listPRBadges', call: () => api.listPRBadges(), expectedPath: '/prs/badges' },
    { name: 'syncRepo', call: () => api.syncRepo(repoId), expectedPath: `/repos/${encodedRepoId}/sync`, expectedMethod: 'POST' },
    { name: 'syncRepo retrying the rebase', call: () => api.syncRepo(repoId, { retryRebase: true }), expectedPath: `/repos/${encodedRepoId}/sync`, expectedMethod: 'POST', expectedBody: { retryRebase: true } },
    { name: 'getRebaseAssist', call: () => api.getRebaseAssist(repoId), expectedPath: `/repos/${encodedRepoId}/rebase-assist` },
    { name: 'cancelRebaseAssist', call: () => api.cancelRebaseAssist(repoId), expectedPath: `/repos/${encodedRepoId}/rebase-assist`, expectedMethod: 'DELETE' },
    { name: 'runCantrip', call: () => api.runCantrip('spell/name', repoId), expectedPath: '/cantrips/spell%2Fname/run', expectedMethod: 'POST', expectedBody: { repo: repoId } },
    { name: 'getCantrips', call: () => api.getCantrips(), expectedPath: '/cantrips' },
    { name: 'checkCantripAvailability', call: () => api.checkCantripAvailability(repoId), expectedPath: '/cantrips/availability', expectedMethod: 'POST', expectedBody: { repo: repoId } },
    { name: 'listRunes', call: () => api.listRunes(), expectedPath: '/runes' },
    { name: 'listAspects', call: () => api.listAspects(), expectedPath: '/aspects' },
    { name: 'getGolemClusters', call: () => api.getGolemClusters(), expectedPath: '/golem/clusters' },
    { name: 'getSession', call: () => api.getSession(repoId), expectedPath: `/repos/${encodedRepoId}/session` },
    { name: 'getRecentSession default', call: () => api.getRecentSession(repoId), expectedPath: `/repos/${encodedRepoId}/session/recent?n=10` },
    { name: 'getRecentSession custom', call: () => api.getRecentSession(repoId, 3), expectedPath: `/repos/${encodedRepoId}/session/recent?n=3` },
    { name: 'clearSession', call: () => api.clearSession(repoId), expectedPath: `/repos/${encodedRepoId}/session`, expectedMethod: 'DELETE' },
    { name: 'getClusterHealth', call: () => api.getClusterHealth(), expectedPath: '/cluster/health' },
    { name: 'getClusterPodProblems', call: () => api.getClusterPodProblems(), expectedPath: '/cluster/pods/problems' },
    { name: 'getClusterNodeResources', call: () => api.getClusterNodeResources(), expectedPath: '/cluster/nodes/resources' },
    { name: 'getClusterEvents', call: () => api.getClusterEvents(), expectedPath: '/cluster/events' },
    { name: 'getClusterCharts', call: () => api.getClusterCharts(), expectedPath: '/cluster/charts' },
    { name: 'getClusterHelmReleases', call: () => api.getClusterHelmReleases(), expectedPath: '/cluster/helm/releases' },
    { name: 'getClusterDeployDrift', call: () => api.getClusterDeployDrift(), expectedPath: '/cluster/deploys/drift' },
    { name: 'getVersion', call: () => api.getVersion(), expectedPath: '/version' },
    { name: 'getSecurityStatus', call: () => api.getSecurityStatus(repoId), expectedPath: `/repos/${encodedRepoId}/security/status` },
    { name: 'triggerSecurityScan without opts', call: () => api.triggerSecurityScan(repoId), expectedPath: `/repos/${encodedRepoId}/security/scan`, expectedMethod: 'POST', expectedBody: { rebuild: undefined } },
    { name: 'triggerSecurityScan with rebuild false', call: () => api.triggerSecurityScan(repoId, { rebuild: false }), expectedPath: `/repos/${encodedRepoId}/security/scan`, expectedMethod: 'POST', expectedBody: { rebuild: false } },
    { name: 'triggerSecurityFix with opts', call: () => api.triggerSecurityFix(repoId, ['CVE-1'], { resume: true, restart: false }), expectedPath: `/repos/${encodedRepoId}/security/fix`, expectedMethod: 'POST', expectedBody: { cves: ['CVE-1'], resume: true, restart: false } },
    { name: 'triggerSecurityFix without opts', call: () => api.triggerSecurityFix(repoId, ['CVE-2']), expectedPath: `/repos/${encodedRepoId}/security/fix`, expectedMethod: 'POST', expectedBody: { cves: ['CVE-2'], resume: undefined, restart: undefined } },
    { name: 'cancelSecurityFix', call: () => api.cancelSecurityFix(repoId), expectedPath: `/repos/${encodedRepoId}/security/fix/cancel`, expectedMethod: 'POST' },
    { name: 'clearSecurityFixState', call: () => api.clearSecurityFixState(repoId), expectedPath: `/repos/${encodedRepoId}/security/fix-state`, expectedMethod: 'DELETE' },
    { name: 'listAssignedPRs refresh', call: () => api.listAssignedPRs(true), expectedPath: '/prs?refresh=true' },
    { name: 'listAssignedPRs cached', call: () => api.listAssignedPRs(false), expectedPath: '/prs' },
    { name: 'bulkPRAction', call: () => api.bulkPRAction('auto-approve', prs), expectedPath: '/prs/bulk-action', expectedMethod: 'POST', expectedBody: { action: 'auto-approve', prs } },
  ];
}

beforeEach(() => {
  vi.restoreAllMocks();
  document.head.innerHTML = '';
  document.body.innerHTML = '';
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('api request-backed methods', () => {
  it.each(requestCases())('calls $name endpoint', async ({ call, expectedPath, expectedMethod, expectedBody }) => {
    stubFetch();

    await expect(call()).resolves.toEqual(jsonPayload);

    expectLastFetch(expectedPath, { method: expectedMethod, body: expectedBody });
  });
});

describe('api.getGolemClusters', () => {
  it('returns the clusters and their context status', async () => {
    const response: GolemClustersResponse = {
      active: 'prod',
      clusters: [{ name: 'prod', kubeContext: 'prod-context', registries: ['registry-a'] }],
      status: { state: 'drifted', currentContext: 'dev', expectedContext: 'prod-context', remedy: 'switch' },
    };
    stubFetch(mockJsonResponse(response));

    await expect(api.getGolemClusters()).resolves.toEqual(response);
    expectLastFetch('/golem/clusters');
  });
});
