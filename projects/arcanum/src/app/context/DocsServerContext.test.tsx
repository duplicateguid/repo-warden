import { act, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DocsState } from '../api/client';
import { DOCS_POLL_IDLE_MS, DocsServerProvider, useDocsServer } from './DocsServerContext';

const apiMock = vi.hoisted(() => ({ getDocsStatus: vi.fn(), startDocs: vi.fn(), stopDocs: vi.fn() }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({ toast: { error: vi.fn() } }));

const RUNNING: DocsState = { status: 'running', repoId: 'r1', repoName: 'acme', url: 'http://localhost:1313/' };
const POLLS = 4;

let renders = 0;
function Reader() {
  renders += 1;
  return <p>{useDocsServer().state.status}</p>;
}

function setVisibility(state: DocumentVisibilityState) {
  vi.spyOn(document, 'visibilityState', 'get').mockReturnValue(state);
}

// One act per poll: a single one would batch their renders into one.
async function passPolls() {
  for (let i = 0; i < POLLS; i++) {
    await act(async () => { await vi.advanceTimersByTimeAsync(DOCS_POLL_IDLE_MS); });
  }
}

async function renderReader() {
  render(<DocsServerProvider><Reader /></DocsServerProvider>);
  await act(async () => {});
  renders = 0;
  apiMock.getDocsStatus.mockClear();
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.resetAllMocks();
  // A new object each time, as a response body is.
  apiMock.getDocsStatus.mockImplementation(async () => ({ ...RUNNING }));
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe('DocsServerProvider polling', () => {
  it('does not render its readers for an answer that says nothing new', async () => {
    await renderReader();

    await passPolls();

    expect(apiMock.getDocsStatus).toHaveBeenCalledTimes(POLLS);
    expect(renders).toBe(0);
  });

  it.each<[string, DocsState]>([
    ['status', { ...RUNNING, status: 'stopped' }],
    ['repository', { ...RUNNING, repoId: 'r2' }],
    ['repository name', { ...RUNNING, repoName: 'other' }],
    ['address', { ...RUNNING, url: 'http://localhost:1314/' }],
    ['error', { ...RUNNING, error: 'boom' }],
  ])('renders its readers once for a new %s', async (_what, next) => {
    await renderReader();
    apiMock.getDocsStatus.mockImplementation(async () => ({ ...next }));

    await passPolls();

    expect(renders).toBe(1);
  });

  it('asks nothing while the tab is hidden, and at once when it is shown', async () => {
    await renderReader();

    setVisibility('hidden');
    await passPolls();
    expect(apiMock.getDocsStatus).not.toHaveBeenCalled();

    apiMock.getDocsStatus.mockResolvedValue({ status: 'stopped' });
    setVisibility('visible');
    await act(async () => { document.dispatchEvent(new Event('visibilitychange')); });
    expect(screen.getByText('stopped')).toBeInTheDocument();
  });
});
