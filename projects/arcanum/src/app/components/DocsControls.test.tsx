import { act, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { DocsState } from '../api/client';

const apiMock = vi.hoisted(() => ({
  getDocsStatus: vi.fn(),
  startDocs: vi.fn(),
  stopDocs: vi.fn(),
}));
const toastMock = vi.hoisted(() => ({ error: vi.fn(), success: vi.fn() }));

vi.mock('../api/client', () => ({ api: apiMock }));
vi.mock('sonner', () => ({ toast: toastMock }));

import { CardDocsControls, HeaderDocsStatus, docsHost, docsPort } from './DocsControls';
import { DOCS_POLL_STARTING_MS, DocsServerProvider } from '../context/DocsServerContext';

const REPO_ID = 'repo-1';
const SITE_URL = 'http://localhost:1313/';
const STOPPED: DocsState = { status: 'stopped' };
const STARTING: DocsState = { status: 'starting', repoId: REPO_ID, repoName: 'acme' };
const RUNNING: DocsState = { status: 'running', repoId: REPO_ID, repoName: 'acme', url: SITE_URL };
const FAILED: DocsState = { status: 'failed', repoId: REPO_ID, repoName: 'acme', error: 'module not found' };

function renderControls(repoId = REPO_ID, hasDocs = true) {
  return render(
    <DocsServerProvider>
      <HeaderDocsStatus />
      <div data-testid="card">
        <CardDocsControls repoId={repoId} hasDocs={hasDocs} />
      </div>
    </DocsServerProvider>,
  );
}

describe('docs controls', () => {
  beforeEach(() => {
    vi.resetAllMocks();
    apiMock.getDocsStatus.mockResolvedValue(STOPPED);
    apiMock.stopDocs.mockResolvedValue(STOPPED);
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('offers nothing on a repo without a docs site', async () => {
    renderControls(REPO_ID, false);
    await waitFor(() => expect(apiMock.getDocsStatus).toHaveBeenCalled());
    expect(screen.getByTestId('card')).toBeEmptyDOMElement();
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it('starts the docs from the card and shows them starting, then running', async () => {
    apiMock.startDocs.mockResolvedValue(STARTING);
    renderControls();

    await userEvent.click(screen.getByRole('button', { name: 'Serve docs' }));
    expect(apiMock.startDocs).toHaveBeenCalledWith(REPO_ID);
    expect(await screen.findByText('Starting hugo…')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Docs starting · acme');

    apiMock.getDocsStatus.mockResolvedValue(RUNNING);
    await waitFor(
      () => expect(screen.getByRole('link', { name: 'Docs :1313' })).toHaveAttribute('href', SITE_URL),
      { timeout: DOCS_POLL_STARTING_MS * 3 },
    );
    expect(screen.getByRole('status')).toHaveTextContent('Docs running · acme');
    expect(screen.getByRole('link', { name: 'localhost:1313' })).toHaveAttribute('href', SITE_URL);
  });

  it('stops the docs from the header and from the card', async () => {
    apiMock.getDocsStatus.mockResolvedValue(RUNNING);
    renderControls();

    const stopButtons = await screen.findAllByRole('button', { name: 'Stop docs' });
    expect(stopButtons).toHaveLength(2);
    await userEvent.click(stopButtons[0]);

    expect(apiMock.stopDocs).toHaveBeenCalledTimes(1);
    await waitFor(() => expect(screen.queryByRole('status')).not.toBeInTheDocument());
    expect(screen.getByRole('button', { name: 'Serve docs' })).toBeInTheDocument();
  });

  it('leaves another repo with a Serve button while docs run elsewhere', async () => {
    apiMock.getDocsStatus.mockResolvedValue(RUNNING);
    renderControls('other-repo');

    expect(await screen.findByRole('status')).toHaveTextContent('acme');
    expect(screen.getByRole('button', { name: 'Serve docs' })).toBeInTheDocument();
  });

  it('reports a failure once, on the card and in a toast', async () => {
    apiMock.startDocs.mockResolvedValue(STARTING);
    renderControls();
    await userEvent.click(screen.getByRole('button', { name: 'Serve docs' }));

    apiMock.getDocsStatus.mockResolvedValue(FAILED);
    await waitFor(() => expect(screen.getByText('Docs failed')).toHaveAttribute('title', 'module not found'), {
      timeout: DOCS_POLL_STARTING_MS * 3,
    });
    expect(toastMock.error).toHaveBeenCalledTimes(1);
    expect(toastMock.error).toHaveBeenCalledWith('Docs for acme failed: module not found');
    expect(screen.queryByRole('status')).not.toBeInTheDocument();
  });

  it.each([
    { action: 'start', label: 'Serve docs', initial: STOPPED, message: 'Could not start docs: boom' },
    { action: 'stop', label: 'Stop docs', initial: RUNNING, message: 'Could not stop docs: boom' },
  ])('says so when the $action request fails', async ({ label, initial, message }) => {
    apiMock.getDocsStatus.mockResolvedValue(initial);
    apiMock.startDocs.mockRejectedValue(new Error('boom'));
    apiMock.stopDocs.mockRejectedValue(new Error('boom'));
    renderControls();

    await userEvent.click((await screen.findAllByRole('button', { name: label }))[0]);
    await waitFor(() => expect(toastMock.error).toHaveBeenCalledWith(message));
  });

  it('keeps the last known state when a poll fails', async () => {
    apiMock.getDocsStatus.mockRejectedValue(new Error('offline'));
    renderControls();
    await act(async () => {});
    expect(screen.getByRole('button', { name: 'Serve docs' })).toBeInTheDocument();
    expect(toastMock.error).not.toHaveBeenCalled();
  });

  it('does nothing outside a provider', async () => {
    render(<CardDocsControls repoId={REPO_ID} hasDocs />);
    await userEvent.click(screen.getByRole('button', { name: 'Serve docs' }));
    expect(apiMock.startDocs).not.toHaveBeenCalled();
  });
});

describe('docs URL helpers', () => {
  it.each([
    { url: SITE_URL, host: 'localhost:1313', port: ':1313' },
    { url: 'http://localhost/', host: 'localhost', port: '' },
    { url: 'not a url', host: 'not a url', port: '' },
    { url: undefined, host: '', port: '' },
  ])('reads $url as host "$host" and port "$port"', ({ url, host, port }) => {
    expect(docsHost(url)).toBe(host);
    expect(docsPort(url)).toBe(port);
  });
});
