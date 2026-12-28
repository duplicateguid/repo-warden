import { lazy, Suspense } from 'react';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { BrowserRouter, Route, Routes, useNavigate } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ShellProvider } from '../shell/ShellContext';
import { RepoDetailView } from './RepoDetailView';
import type { RepoWorkspace } from './useRepoWorkspace';

// The real view, content and terminal; only the browser pieces jsdom lacks are
// faked. BrowserRouter keeps the command in window.history.state, as a reload does.
vi.mock('@xterm/xterm', () => ({
  Terminal: vi.fn(function () {
    return { options: {}, open: vi.fn(), loadAddon: vi.fn(), write: vi.fn(), onData: vi.fn(), dispose: vi.fn() };
  }),
}));
vi.mock('@xterm/addon-fit', () => ({
  FitAddon: vi.fn(function () {
    return { fit: vi.fn(), proposeDimensions: vi.fn() };
  }),
}));
vi.mock('@xterm/addon-web-links', () => ({ WebLinksAddon: vi.fn(function () { return {}; }) }));
vi.mock('@xterm/xterm/css/xterm.css', () => ({}));
vi.mock('../context/AppearanceContext', () => ({
  useAppearance: () => ({ appearance: { terminalFontSize: 15 }, terminalFontStack: 'MockMono' }),
}));
vi.mock('../components/security/SecurityTab', () => ({ SecurityTab: () => null }));

const sockets: FakeWebSocket[] = [];
const sent: string[] = [];

class FakeWebSocket {
  static OPEN = 1;
  binaryType: BinaryType = 'blob';
  readyState = 0;
  onopen: (() => void) | null = null;
  close = vi.fn();

  constructor() {
    sockets.push(this);
  }

  send(data: Uint8Array): void {
    sent.push(new TextDecoder().decode(data));
  }

  open(): void {
    this.readyState = FakeWebSocket.OPEN;
    this.onopen?.();
  }
}

const COMMAND = 'echo cantrip';
const SENT_LINE = `${COMMAND}\n`;
const URL_PATH = '/repo/r1?tab=terminal';

const ws = {
  repositories: [{ id: 'r1', name: 'arcanum', path: '/repos/arcanum', branch: 'main', hasGolem: false }],
  installedPlugins: [],
  aspectsListed: true,
  loadingRepos: new Set<string>(),
  handleRepoAction: vi.fn(),
} as unknown as RepoWorkspace;

const familiars = { data: null, available: false, loading: false, error: '', reload: () => {} };

function RunAgain() {
  const navigate = useNavigate();
  return <button onClick={() => navigate(URL_PATH, { state: { command: COMMAND, key: 2 } })}>run again</button>;
}

const ELSEWHERE = '/elsewhere';
// A view whose code never arrives, so the page being left stays on screen.
const PendingView = lazy(() => new Promise<never>(() => {}));

function Leave() {
  const navigate = useNavigate();
  return <button onClick={() => navigate(ELSEWHERE)}>leave</button>;
}

function loadPage() {
  return render(
    <ShellProvider>
      <BrowserRouter>
        <RunAgain />
        <Leave />
        <Suspense fallback={null}>
          <Routes>
            <Route path="/repo/:repoId" element={<RepoDetailView ws={ws} familiars={familiars} />} />
            <Route path={ELSEWHERE} element={<PendingView />} />
          </Routes>
        </Suspense>
      </BrowserRouter>
    </ShellProvider>,
  );
}

async function connectedSocket(count: number) {
  await vi.waitFor(() => expect(sockets).toHaveLength(count));
  return sockets[count - 1];
}

/** Opens the socket and waits past the delay after which the prompt is taken to be ready. */
async function reachPrompt(socket: FakeWebSocket) {
  act(() => socket.open());
  await act(() => new Promise((resolve) => setTimeout(resolve, 300)));
}

beforeEach(() => {
  sockets.length = 0;
  sent.length = 0;
  sessionStorage.clear();
  vi.stubGlobal('WebSocket', FakeWebSocket);
  vi.stubGlobal('ResizeObserver', vi.fn(function () {
    return { observe: vi.fn(), disconnect: vi.fn() };
  }));
  globalThis.history.replaceState({ usr: { command: COMMAND, key: 1 }, key: 'start', idx: 0 }, '', URL_PATH);
});

afterEach(() => {
  vi.unstubAllGlobals();
  globalThis.history.replaceState(null, '', '/');
});

describe('a command run in the repository terminal', () => {
  it('is consumed once sent, so a reload does not run it again', async () => {
    const page = loadPage();
    const socket = await connectedSocket(1);

    await reachPrompt(socket);

    expect(sent).toEqual([SENT_LINE]);
    expect(globalThis.history.state.usr).toBeNull();
    expect(`${globalThis.location.pathname}${globalThis.location.search}`).toBe(URL_PATH);
    expect(sockets).toHaveLength(1);
    expect(socket.close).not.toHaveBeenCalled();

    page.unmount();
    loadPage();
    await reachPrompt(await connectedSocket(2));

    expect(sent).toEqual([SENT_LINE]);
  });

  it('is kept for the next load when the page reloads before it is sent', async () => {
    const page = loadPage();
    await connectedSocket(1);
    page.unmount();

    loadPage();
    await reachPrompt(await connectedSocket(2));

    expect(sent).toEqual([SENT_LINE]);
  });

  it('does not pull the user back when they leave before it is sent, nor run again on Back', async () => {
    const page = loadPage();
    const socket = await connectedSocket(1);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'leave' }));
    });
    expect(globalThis.location.pathname).toBe(ELSEWHERE);

    await reachPrompt(socket);

    expect(sent).toEqual([SENT_LINE]);
    expect(globalThis.location.pathname).toBe(ELSEWHERE);

    page.unmount();
    globalThis.history.back();
    await vi.waitFor(() => expect(`${globalThis.location.pathname}${globalThis.location.search}`).toBe(URL_PATH));
    loadPage();
    await reachPrompt(await connectedSocket(2));

    expect(sent).toEqual([SENT_LINE]);
  });

  it('runs again on the same socket when chosen again', async () => {
    loadPage();
    await reachPrompt(await connectedSocket(1));

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'run again' }));
    });

    expect(sent).toEqual([SENT_LINE, SENT_LINE]);
    expect(sockets).toHaveLength(1);
    expect(globalThis.history.state.usr).toBeNull();
  });
});
