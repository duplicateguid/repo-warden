import { ReadableStream as NodeReadableStream } from 'node:stream/web';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  ApiError,
  api,
  isSSEHeartbeat,
  parseSSEFrame,
  request,
  type FixStatusHandlers,
  type GolemClustersResponse,
} from './client';

type FetchMock = ReturnType<typeof vi.fn>;
type ApiCallCase = {
  name: string;
  call: () => Promise<unknown>;
  expectedPath: string;
  expectedMethod?: string;
  expectedBody?: unknown;
};
type HandlerMocks = Required<{
  [Key in keyof FixStatusHandlers]: NonNullable<FixStatusHandlers[Key]>;
}>;

const ReadableStreamCtor = (globalThis.ReadableStream ?? NodeReadableStream) as typeof globalThis.ReadableStream;
const jsonPayload = { ok: true, value: 'payload' };
const repoId = 'repo/one';
const encodedRepoId = 'repo%2Fone';

function mockJsonResponse(body: unknown = jsonPayload, init: { ok?: boolean; status?: number; statusText?: string } = {}) {
  return {
    ok: init.ok ?? true,
    status: init.status ?? 200,
    statusText: init.statusText ?? 'OK',
    json: vi.fn().mockResolvedValue(body),
  };
}

function stubFetch(response = mockJsonResponse()): FetchMock {
  const fetchMock = vi.fn().mockResolvedValue(response);
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

function expectLastFetch(expectedPath: string, expected: { method?: string; body?: unknown; token?: string } = {}): void {
  const fetchMock = vi.mocked(fetch);
  expect(fetchMock).toHaveBeenCalledTimes(1);
  const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit | undefined];
  expect(url).toBe(`/api${expectedPath}`);
  expect(init?.method).toBe(expected.method);
  const headers = expected.token
    ? { 'Content-Type': 'application/json', Authorization: `Bearer ${expected.token}` }
    : { 'Content-Type': 'application/json' };
  expect(init?.headers).toEqual(headers);
  expect(init?.body).toBe(expected.body === undefined ? undefined : JSON.stringify(expected.body));
}

function setAuthToken(token: string): void {
  const meta = document.createElement('meta');
  meta.setAttribute('name', 'arc-auth-token');
  meta.setAttribute('content', token);
  document.head.appendChild(meta);
}

function streamFromChunks(chunks: string[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();
  let index = 0;

  return new ReadableStreamCtor<Uint8Array>({
    pull(controller) {
      if (index < chunks.length) {
        controller.enqueue(encoder.encode(chunks[index]));
        index += 1;
        return;
      }
      controller.close();
    },
  });
}

function createHandlers(): HandlerMocks {
  return {
    onStep: vi.fn(),
    onOutput: vi.fn(),
    onDone: vi.fn(),
    onError: vi.fn(),
    onHeartbeat: vi.fn(),
  };
}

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
    { name: 'openTerminal in a worktree', call: () => api.openTerminal(repoId, '/worktree'), expectedPath: `/repos/${encodedRepoId}/terminal`, expectedMethod: 'POST', expectedBody: { path: '/worktree' } },
    { name: 'listFamiliars', call: () => api.listFamiliars(), expectedPath: '/familiars' },
    { name: 'refreshFamiliars', call: () => api.refreshFamiliars(), expectedPath: '/familiars/refresh', expectedMethod: 'POST' },
    { name: 'resumeSession', call: () => api.resumeSession('session/one'), expectedPath: '/familiars/session%2Fone/resume', expectedMethod: 'POST' },
    { name: 'getLastCommit', call: () => api.getLastCommit(repoId), expectedPath: `/repos/${encodedRepoId}/last-commit` },
    { name: 'amendRepo explicit', call: () => api.amendRepo(repoId, { push: false, message: 'fix' }), expectedPath: `/repos/${encodedRepoId}/amend`, expectedMethod: 'POST', expectedBody: { push: false, message: 'fix' } },
    { name: 'amendRepo defaults', call: () => api.amendRepo(repoId), expectedPath: `/repos/${encodedRepoId}/amend`, expectedMethod: 'POST', expectedBody: { push: true, message: '' } },
    { name: 'getRepoPR with branch', call: () => api.getRepoPR(repoId, 'feature/x'), expectedPath: `/repos/${encodedRepoId}/pr?branch=feature%2Fx` },
    { name: 'getRepoPR without branch', call: () => api.getRepoPR(repoId), expectedPath: `/repos/${encodedRepoId}/pr` },
    { name: 'syncRepo', call: () => api.syncRepo(repoId), expectedPath: `/repos/${encodedRepoId}/sync`, expectedMethod: 'POST' },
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
    { name: 'postSync', call: () => api.postSync(['repo-1', 'repo-2']), expectedPath: '/post-sync', expectedMethod: 'POST', expectedBody: { updatedRepoIds: ['repo-1', 'repo-2'] } },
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

describe('ApiError', () => {
  it('exposes status, message, and name', () => {
    const error = new ApiError(418, 'short and stout');

    expect(error).toBeInstanceOf(Error);
    expect(error.name).toBe('ApiError');
    expect(error.status).toBe(418);
    expect(error.message).toBe('short and stout');
  });
});

describe('request', () => {
  it('does not parse the body of a 204', async () => {
    const response = mockJsonResponse(undefined, { status: 204 });
    stubFetch(response);

    await expect(request('/done', { method: 'POST' })).resolves.toBeUndefined();
    expect(response.json).not.toHaveBeenCalled();
  });

  it('returns parsed JSON and sends content type without a token', async () => {
    stubFetch(mockJsonResponse({ answer: 42 }));

    await expect(request<{ answer: number }>('/answer')).resolves.toEqual({ answer: 42 });
    expectLastFetch('/answer');
  });

  it('adds the authorization header when the auth token meta tag exists', async () => {
    setAuthToken('secret-token');
    stubFetch(mockJsonResponse({ answer: 42 }));

    await expect(request('/answer', { method: 'POST', body: JSON.stringify({ ok: true }) })).resolves.toEqual({ answer: 42 });
    expectLastFetch('/answer', { method: 'POST', body: { ok: true }, token: 'secret-token' });
  });

  it('throws ApiError with the server error message when the response is not ok', async () => {
    stubFetch(mockJsonResponse({ error: 'bad request' }, { ok: false, status: 400, statusText: 'Bad Request' }));

    await expect(request('/fails')).rejects.toMatchObject({ name: 'ApiError', status: 400, message: 'bad request' });
  });

  it('falls back to statusText when the error body has no error field', async () => {
    stubFetch(mockJsonResponse({}, { ok: false, status: 404, statusText: 'Not Found' }));

    await expect(request('/missing')).rejects.toMatchObject({ status: 404, message: 'Not Found' });
  });

  it('falls back to statusText when parsing the error body fails', async () => {
    const response = mockJsonResponse({}, { ok: false, status: 500, statusText: 'Server Error' });
    response.json.mockRejectedValue(new Error('invalid json'));
    stubFetch(response);

    await expect(request('/broken')).rejects.toMatchObject({ status: 500, message: 'Server Error' });
  });

  it.each([
    {
      name: 'carries a machine code when the server sends one',
      body: { error: 'operation refused', code: 'operation_refused' },
      wantCode: 'operation_refused',
    },
    { name: 'leaves the code undefined when the server sends none', body: { error: 'plain failure' }, wantCode: undefined },
  ])('$name', async ({ body, wantCode }) => {
    stubFetch(mockJsonResponse(body, { ok: false, status: 400, statusText: 'Bad Request' }));

    await expect(request('/refused')).rejects.toMatchObject({ name: 'ApiError', code: wantCode });
  });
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

describe('api security methods with direct fetch', () => {
  it.each([
    { name: 'getSecurityResults', call: () => api.getSecurityResults(repoId), path: `/repos/${encodedRepoId}/security` },
    { name: 'getSecurityFixState', call: () => api.getSecurityFixState(repoId), path: `/repos/${encodedRepoId}/security/fix/state` },
  ])('returns parsed JSON for $name when the response is ok', async ({ call, path }) => {
    setAuthToken('security-token');
    stubFetch(mockJsonResponse({ status: 'complete' }));

    await expect(call()).resolves.toEqual({ status: 'complete' });

    const [url, init] = vi.mocked(fetch).mock.calls[0] as [string, RequestInit | undefined];
    expect(url).toBe(`/api${path}`);
    expect(init?.headers).toEqual({ 'Content-Type': 'application/json', Authorization: 'Bearer security-token' });
  });

  it.each([
    { name: 'getSecurityResults', call: () => api.getSecurityResults(repoId) },
    { name: 'getSecurityFixState', call: () => api.getSecurityFixState(repoId) },
  ])('returns null for $name when the response is not ok', async ({ call }) => {
    const response = mockJsonResponse({ status: 'ignored' }, { ok: false, status: 503, statusText: 'Unavailable' });
    stubFetch(response);

    await expect(call()).resolves.toBeNull();
    expect(response.json).not.toHaveBeenCalled();
  });
});

describe('SSE helpers', () => {
  it.each([
    [': keep-alive', true],
    ['   : padded heartbeat', true],
    ['event: step', false],
    ['', false],
  ])('classifies %j as heartbeat=%s', (block, expected) => {
    expect(isSSEHeartbeat(block)).toBe(expected);
  });

  it.each([
    ['event: step\ndata: {"step":1}', { event: 'step', data: '{"step":1}' }],
    ['id: 1\nretry: 1000', { event: '', data: '' }],
    ['event: first\nevent: done\ndata: old\ndata: new', { event: 'done', data: 'new' }],
    ['event:no-space\ndata: value:with:colons', { event: '', data: 'value:with:colons' }],
  ])('parses SSE frame %j', (block, expected) => {
    expect(parseSSEFrame(block)).toEqual(expected);
  });
});

describe('api.streamSecurityFixStatus', () => {
  it('dispatches step, output, heartbeat, and done frames from a readable stream', async () => {
    const handlers = createHandlers();
    const fetchMock = vi.fn().mockResolvedValue({
      ok: true,
      body: streamFromChunks([
        ': keep-alive\n\nevent: step\ndata: {"step":2,"status":"running","message":"fixing"}\n\nevent: out',
        'put\ndata: {"line":"patched"}\n\nevent: done\ndata: {"status":"ok","prURL":"https://example/pr"}\n\n',
      ]),
    });
    vi.stubGlobal('fetch', fetchMock);

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onDone).toHaveBeenCalledWith({ status: 'ok', prURL: 'https://example/pr', error: undefined });
    });
    expect(fetchMock).toHaveBeenCalledWith(`/api/repos/${encodedRepoId}/security/fix/status`, {
      headers: {},
      signal: expect.any(AbortSignal),
    });
    expect(handlers.onHeartbeat).toHaveBeenCalledTimes(1);
    expect(handlers.onStep).toHaveBeenCalledWith({ step: 2, status: 'running', message: 'fixing' });
    expect(handlers.onOutput).toHaveBeenCalledWith('patched');
    expect(handlers.onError).not.toHaveBeenCalled();
    expect(() => abort()).not.toThrow();
  });

  it('sends stream authorization when the auth token meta tag exists', async () => {
    setAuthToken('stream-token');
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      body: streamFromChunks(['event: done\ndata: {"status":"ok"}\n\n']),
    }));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onDone).toHaveBeenCalled();
    });
    const [, init] = vi.mocked(fetch).mock.calls[0] as [string, RequestInit | undefined];
    expect(init?.headers).toEqual({ Authorization: 'Bearer stream-token' });
    abort();
  });

  it.each([
    { name: 'malformed JSON', block: 'event: step\ndata: not-json\n\n' },
    { name: 'unknown event', block: 'event: mystery\ndata: {"ignored":true}\n\n' },
    { name: 'missing event and data', block: 'id: 1\nretry: 1000\n\n' },
  ])('ignores $name frames and keeps reading', async ({ block }) => {
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
      ok: true,
      body: streamFromChunks([
        block,
        'event: done\ndata: {"status":"ok"}\n\n',
      ]),
    }));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onDone).toHaveBeenCalledWith({ status: 'ok', prURL: undefined, error: undefined });
    });
    expect(handlers.onStep).not.toHaveBeenCalled();
    expect(handlers.onOutput).not.toHaveBeenCalled();
    expect(handlers.onError).not.toHaveBeenCalled();
    abort();
  });

  it.each([
    { name: 'not ok', response: { ok: false, body: streamFromChunks([]) } },
    { name: 'missing body', response: { ok: true, body: null } },
  ])('calls onError when the response is $name', async ({ response }) => {
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(response));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onError).toHaveBeenCalledTimes(1);
    });
    expect(handlers.onDone).not.toHaveBeenCalled();
    abort();
  });

  it('returns an abort function that aborts the in-flight request', async () => {
    const handlers = createHandlers();
    const neverResolves = new Promise(() => {});
    vi.stubGlobal('fetch', vi.fn().mockReturnValue(neverResolves));

    const abort = api.streamSecurityFixStatus(repoId, handlers);
    await vi.waitFor(() => {
      expect(fetch).toHaveBeenCalled();
    });
    const [, init] = vi.mocked(fetch).mock.calls[0] as [string, RequestInit | undefined];

    abort();

    expect(init?.signal).toBeInstanceOf(AbortSignal);
    expect(init?.signal?.aborted).toBe(true);
    expect(handlers.onError).not.toHaveBeenCalled();
  });

  it('calls onError when fetch rejects before being aborted', async () => {
    const handlers = createHandlers();
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('network down')));

    const abort = api.streamSecurityFixStatus(repoId, handlers);

    await vi.waitFor(() => {
      expect(handlers.onError).toHaveBeenCalledTimes(1);
    });
    abort();
  });
});
