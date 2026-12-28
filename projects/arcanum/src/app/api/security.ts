import { authHeaders, fetchWithAuth, getAuthToken } from '../lib/authToken';
import { API_BASE, request } from './request';
import type { FixStatusHandlers } from './types/security';

/** True when an SSE block is a heartbeat comment (a line starting with ':'). */
export function isSSEHeartbeat(block: string): boolean {
  return block.trimStart().startsWith(':');
}

/** Parse a single SSE block into its `event`/`data` fields (empty strings when absent). */
export function parseSSEFrame(block: string): { event: string; data: string } {
  let event = '';
  let data = '';
  for (const line of block.split('\n')) {
    if (line.startsWith('event: ')) event = line.slice(7);
    else if (line.startsWith('data: ')) data = line.slice(6);
  }
  return { event, data };
}

/**
 * Routes one parsed SSE frame to the matching handler. Returns `true` when the
 * stream is complete (a `done` event) so the caller can stop reading.
 */
function dispatchFixStatusFrame(event: string, data: string, handlers: FixStatusHandlers): boolean {
  let parsed: { step?: number; status?: string; message?: string; line?: string; prURL?: string; error?: string };
  try {
    parsed = JSON.parse(data);
  } catch {
    return false; // skip malformed SSE
  }
  switch (event) {
    case 'step':
      handlers.onStep?.({ step: parsed.step ?? 0, status: parsed.status ?? '', message: parsed.message ?? '' });
      return false;
    case 'output':
      handlers.onOutput?.(parsed.line ?? '');
      return false;
    case 'done':
      handlers.onDone?.({ status: parsed.status ?? '', prURL: parsed.prURL, error: parsed.error });
      return true;
    default:
      return false;
  }
}

/** Process a single SSE block; returns `true` when the stream is complete. */
function processFixStatusBlock(block: string, handlers: FixStatusHandlers): boolean {
  if (isSSEHeartbeat(block)) {
    handlers.onHeartbeat?.();
    return false;
  }
  const { event, data } = parseSSEFrame(block);
  if (!event || !data) {
    return false;
  }
  return dispatchFixStatusFrame(event, data, handlers);
}

/**
 * Reads the security-fix SSE body, dispatching each block. Resolves true after a
 * `done` event, and false when the stream ends without one, as it does when the
 * daemon stops.
 */
async function readFixStatusStream(body: ReadableStream<Uint8Array>, handlers: FixStatusHandlers): Promise<boolean> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';

  while (true) {
    const { done, value } = await reader.read();
    if (done) return false;

    buffer += decoder.decode(value, { stream: true });
    const parts = buffer.split('\n\n');
    buffer = parts.pop() || '';

    for (const part of parts) {
      if (processFixStatusBlock(part, handlers)) {
        return true;
      }
    }
  }
}

export const securityApi = {
  // Security scanning
  async getSecurityResults(repoId: string): Promise<import('../components/security/types').ScanResult | null> {
    const res = await fetchWithAuth(`${API_BASE}/repos/${encodeURIComponent(repoId)}/security`, { headers: authHeaders() });
    if (!res.ok) return null;
    return res.json();
  },

  async getSecurityStatus(repoId: string): Promise<{ status: string; repoId: string }> {
    return request<{ status: string; repoId: string }>(`/repos/${encodeURIComponent(repoId)}/security/status`);
  },

  async triggerSecurityScan(repoId: string, opts?: { rebuild?: boolean }): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/scan`, {
      method: 'POST',
      body: JSON.stringify({ rebuild: opts?.rebuild }),
    });
  },

  async triggerSecurityFix(repoId: string, cves: string[], opts?: { resume?: boolean; restart?: boolean }): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/fix`, {
      method: 'POST',
      body: JSON.stringify({ cves, resume: opts?.resume, restart: opts?.restart }),
    });
  },

  async cancelSecurityFix(repoId: string): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/fix/cancel`, {
      method: 'POST',
    });
  },

  async getSecurityFixState(repoId: string): Promise<{ status: string; repoId?: string; step?: number; output?: string[]; prUrl?: string; error?: string; startedAt?: string; updatedAt?: string; worktreePath?: string; branchName?: string } | null> {
    const res = await fetchWithAuth(`${API_BASE}/repos/${encodeURIComponent(repoId)}/security/fix/state`, { headers: authHeaders() });
    if (!res.ok) return null;
    return res.json();
  },

  async clearSecurityFixState(repoId: string): Promise<{ status: string }> {
    return request<{ status: string }>(`/repos/${encodeURIComponent(repoId)}/security/fix-state`, {
      method: 'DELETE',
    });
  },

  /**
   * Opens an SSE connection to the fix status endpoint.
   * Returns an abort function to close the connection. Unless it is closed that
   * way, the connection ends with exactly one call of `onDone` or `onError`.
   */
  streamSecurityFixStatus(
    repoId: string,
    handlers: FixStatusHandlers,
  ): () => void {
    const controller = new AbortController();
    const url = `${API_BASE}/repos/${encodeURIComponent(repoId)}/security/fix/status`;

    (async () => {
      try {
        const token = getAuthToken();
        const headers: Record<string, string> = {};
        if (token) headers['Authorization'] = `Bearer ${token}`;

        const resp = await fetchWithAuth(url, {
          headers,
          signal: controller.signal,
        });
        if (!resp.ok || !resp.body) {
          handlers.onError?.();
          return;
        }

        const finished = await readFixStatusStream(resp.body, handlers);
        if (!finished && !controller.signal.aborted) handlers.onError?.();
      } catch {
        if (!controller.signal.aborted) {
          handlers.onError?.();
        }
      }
    })();

    return () => controller.abort();
  },
};
