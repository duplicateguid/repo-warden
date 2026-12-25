import { act, renderHook } from '@testing-library/react';
import type { SyntheticEvent } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { SessionEntry } from '../api/client';
import type { OutputLine } from '../lib/session-output';
import { useSessionOutput } from './useSessionOutput';

const sessionMock = vi.hoisted(() => ({
  useSession: vi.fn(),
}));

const outputMock = vi.hoisted(() => ({
  scrollPositions: new Map<string, number>(),
  sessionEntriesToOutput: vi.fn(),
}));

vi.mock('../context/SessionContext', () => sessionMock);
vi.mock('../lib/session-output', () => outputMock);

const terminalEntry = entry({ id: 'entry-1', tab: 'terminal', command: 'pnpm test' });
const otherTabEntry = entry({ id: 'entry-2', tab: 'golem', command: 'task dev' });

const loadSession = vi.fn();
const appendEntry = vi.fn();
const clearSession = vi.fn();

let currentSession: { entries: SessionEntry[] } | undefined;
let currentIsLoading = false;

function entry(overrides: Partial<SessionEntry> = {}): SessionEntry {
  return {
    id: 'entry',
    timestamp: '2026-06-30T20:00:00.000Z',
    tab: 'terminal',
    command: 'echo ok',
    output: [{ text: 'ok', stream: 'stdout' }],
    exit_code: 0,
    duration: '1s',
    source: 'manual',
    ...overrides,
  };
}

function outputFor(entries: SessionEntry[], expanded: Set<string>): OutputLine[] {
  return entries.flatMap((sessionEntry) => [
    { text: `cmd:${sessionEntry.command}`, stream: 'command', timestamp: sessionEntry.id },
    { text: expanded.has(sessionEntry.id) ? `expanded:${sessionEntry.id}` : `collapsed:${sessionEntry.id}`, stream: expanded.has(sessionEntry.id) ? 'stdout' : 'collapsed' },
  ]);
}

function renderSessionOutput(overrides: Partial<Parameters<typeof useSessionOutput>[0]> = {}) {
  return renderHook(
    (props: Parameters<typeof useSessionOutput>[0]) => useSessionOutput(props),
    { initialProps: { repoId: 'repo-a', tabName: 'terminal', ...overrides } },
  );
}

function attachOutputElement(result: ReturnType<typeof renderSessionOutput>['result'], scrollTop = 0, scrollHeight = 200) {
  const element = document.createElement('div');
  Object.defineProperty(element, 'scrollHeight', { configurable: true, value: scrollHeight });
  element.scrollTop = scrollTop;
  Object.defineProperty(result.current.outputRef, 'current', { configurable: true, value: element });
  return element;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal('requestAnimationFrame', vi.fn((callback: FrameRequestCallback) => {
    callback(0);
    return 1;
  }));
  outputMock.scrollPositions.clear();
  outputMock.sessionEntriesToOutput.mockImplementation(outputFor);
  currentSession = { entries: [terminalEntry, otherTabEntry] };
  currentIsLoading = false;
  loadSession.mockResolvedValue(undefined);
  clearSession.mockResolvedValue(undefined);
  sessionMock.useSession.mockImplementation(() => ({
    session: currentSession,
    isLoading: currentIsLoading,
    loadSession,
    appendEntry,
    clearSession,
  }));
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('useSessionOutput', () => {
  it('loads the session, derives tab-scoped output, and exposes session actions', () => {
    currentIsLoading = true;
    const onSessionSeed = vi.fn();

    const { result } = renderSessionOutput({ onSessionSeed });

    expect(sessionMock.useSession).toHaveBeenCalledWith('repo-a');
    expect(loadSession).toHaveBeenCalledTimes(1);
    expect(outputMock.sessionEntriesToOutput).toHaveBeenCalledWith([terminalEntry], expect.any(Set));
    expect(result.current.output).toEqual(outputFor([terminalEntry], new Set()));
    expect(result.current.isLoading).toBe(true);
    expect(result.current.running).toBe(false);
    expect(result.current.appendEntry).toBe(appendEntry);
    expect(result.current.expandedEntries).toEqual(new Set());
    expect(result.current.sessionLoaded.current).toBe(true);
    expect(onSessionSeed).toHaveBeenCalledWith([terminalEntry]);
  });

  it('leaves output empty and skips seeding when no session has loaded', () => {
    currentSession = undefined;
    const onSessionSeed = vi.fn();

    const { result } = renderSessionOutput({ onSessionSeed });

    expect(result.current.output).toEqual([]);
    expect(result.current.sessionLoaded.current).toBe(false);
    expect(onSessionSeed).not.toHaveBeenCalled();
    expect(outputMock.sessionEntriesToOutput).not.toHaveBeenCalled();
  });

  it('toggles expanded entries and preserves live output appended after history', () => {
    const { result } = renderSessionOutput();
    const target = document.createElement('button');
    target.dataset.entryId = 'entry-1';

    act(() => {
      result.current.handleOutputClick({ target } as unknown as SyntheticEvent);
    });

    expect(result.current.expandedEntries).toEqual(new Set(['entry-1']));
    expect(result.current.output).toEqual(outputFor([terminalEntry], new Set(['entry-1'])));

    const liveLine = { text: 'live output', stream: 'stdout' };
    act(() => {
      result.current.setOutput([...result.current.output, liveLine]);
    });
    act(() => {
      result.current.handleOutputClick({ target } as unknown as SyntheticEvent);
    });

    expect(result.current.output).toEqual([...outputFor([terminalEntry], new Set(['entry-1'])), liveLine]);
  });

  it('saves, restores, and auto-scrolls output positions by repo and tab', () => {
    const { result, rerender } = renderSessionOutput();
    const element = attachOutputElement(result, 17, 300);

    act(() => {
      result.current.handleScroll();
    });

    expect(outputMock.scrollPositions.get('repo-a-terminal')).toBe(17);

    act(() => {
      result.current.setRunning(true);
      result.current.setOutput([{ text: 'new line', stream: 'stdout' }]);
    });

    expect(element.scrollTop).toBe(300);

    outputMock.scrollPositions.set('repo-b-golem', 44);
    currentSession = { entries: [entry({ id: 'entry-3', tab: 'golem', command: 'echo golem' })] };
    rerender({ repoId: 'repo-b', tabName: 'golem' });

    expect(globalThis.requestAnimationFrame).toHaveBeenCalled();
    expect(element.scrollTop).toBe(44);
  });

  it('clears persisted session output and resets expansion and load state', async () => {
    const { result } = renderSessionOutput();
    const target = document.createElement('button');
    target.dataset.entryId = 'entry-1';

    act(() => {
      result.current.handleOutputClick({ target } as unknown as SyntheticEvent);
    });
    expect(result.current.expandedEntries.size).toBe(1);

    await act(async () => {
      await result.current.handleClear();
    });

    expect(clearSession).toHaveBeenCalledTimes(1);
    expect(result.current.output).toEqual([]);
    expect(result.current.expandedEntries).toEqual(new Set());
    expect(result.current.sessionLoaded.current).toBe(false);
  });
});
