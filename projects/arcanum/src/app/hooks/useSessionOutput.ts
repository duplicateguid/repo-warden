import { useState, useRef, useEffect, useCallback, type Dispatch, type SetStateAction, type RefObject } from 'react';
import type { SessionEntry } from '../api/client';
import { useSession } from '../context/SessionContext';
import { type OutputLine, sessionEntriesToOutput, scrollPositions } from '../lib/session-output';

/** How often an unloaded panel asks again; the context decides when to really retry. */
export const RETRY_POLL_MS = 1_000;

interface UseSessionOutputOptions {
  repoId: string;
  tabName: string;
  /** Called once when session is first loaded, with entries filtered by tabName. */
  onSessionSeed?: (entries: SessionEntry[]) => void;
}

export interface UseSessionOutputReturn {
  output: OutputLine[];
  setOutput: Dispatch<SetStateAction<OutputLine[]>>;
  running: boolean;
  setRunning: Dispatch<SetStateAction<boolean>>;
  isLoading: boolean;
  appendEntry: (entry: SessionEntry) => void;
  handleClear: () => Promise<void>;
  handleOutputClick: (e: React.SyntheticEvent) => void;
  expandedEntries: Set<string>;
  outputRef: RefObject<HTMLDivElement | null>;
  handleScroll: () => void;
  sessionLoaded: RefObject<boolean>;
}

/** The history shown at the top of the output, above the lines streamed here. */
interface ShownHistory {
  entries: SessionEntry[];
  lineCount: number;
}

const NO_HISTORY: ShownHistory = { entries: [], lineCount: 0 };

/**
 * Custom hook that encapsulates the full session ↔ output lifecycle.
 * Handles: load, seed, expand/collapse, auto-scroll, scroll save/restore, clear.
 *
 * Any tab that displays session-backed command output can use this hook
 * instead of reimplementing the same 8+ effects.
 */
export function useSessionOutput({ repoId, tabName, onSessionSeed }: UseSessionOutputOptions): UseSessionOutputReturn {
  const { session, isLoading, loadSession, appendEntry: appendToSession, clearSession } = useSession(repoId);
  const [output, setOutput] = useState<OutputLine[]>([]);
  const [running, setRunning] = useState(false);
  // Entries of commands run here: their streamed lines are already in the output.
  const liveIds = useRef(new Set<string>());
  const shownHistory = useRef(NO_HISTORY);
  const [expandedEntries, setExpandedEntries] = useState<Set<string>>(new Set());
  const outputRef = useRef<HTMLDivElement>(null);
  const sessionLoaded = useRef(false);

  const scrollKey = `${repoId}-${tabName}`;

  const appendEntry = useCallback((entry: SessionEntry) => {
    liveIds.current.add(entry.id);
    appendToSession(entry);
  }, [appendToSession]);

  // Puts the history above the live lines, in place of what was shown of it.
  const showHistory = useCallback((entries: SessionEntry[], expanded: Set<string>) => {
    const lines = sessionEntriesToOutput(entries, expanded);
    const { lineCount: replaced } = shownHistory.current;
    shownHistory.current = { entries, lineCount: lines.length };
    setOutput(shown => [...lines, ...shown.slice(replaced)]);
  }, []);

  // Load session on mount
  useEffect(() => {
    loadSession();
  }, [loadSession]);

  // Keep asking while a failed load leaves the panel without its history. Not
  // while a command runs, as the history is only shown once it ends.
  useEffect(() => {
    if (session || running) return;
    const timer = setInterval(() => void loadSession(), RETRY_POLL_MS);
    return () => clearInterval(timer);
  }, [session, running, loadSession]);

  // Seed output from session when it first arrives, or when the command running
  // then ends. The history goes before whatever that command put on screen.
  useEffect(() => {
    if (session && !running && !sessionLoaded.current) {
      sessionLoaded.current = true;
      const entries = session.entries || [];
      const filtered = entries.filter(e => e.tab === tabName);
      showHistory(filtered.filter(e => !liveIds.current.has(e.id)), expandedEntries);
      onSessionSeed?.(filtered);
    }
    // onSessionSeed is intentionally excluded — stable reference expected from caller
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session, running]);

  // Re-render when expandedEntries changes (collapse toggle)
  useEffect(() => {
    if (sessionLoaded.current) showHistory(shownHistory.current.entries, expandedEntries);
  }, [expandedEntries, showHistory]);

  // Auto-scroll only when a command is actively running
  useEffect(() => {
    if (running && outputRef.current) {
      outputRef.current.scrollTop = outputRef.current.scrollHeight;
    }
  }, [output, running]);

  // Restore scroll position after session loads
  useEffect(() => {
    if (session && sessionLoaded.current && outputRef.current) {
      const savedPos = scrollPositions.get(scrollKey);
      if (savedPos !== undefined) {
        requestAnimationFrame(() => {
          if (outputRef.current) outputRef.current.scrollTop = savedPos;
        });
      }
    }
  }, [session, scrollKey]);

  // Save scroll position on scroll
  const handleScroll = useCallback(() => {
    if (outputRef.current) {
      scrollPositions.set(scrollKey, outputRef.current.scrollTop);
    }
  }, [scrollKey]);

  const handleClear = useCallback(async () => {
    await clearSession();
    shownHistory.current = NO_HISTORY;
    setOutput([]);
    setExpandedEntries(new Set());
    sessionLoaded.current = false;
  }, [clearSession]);

  const handleOutputClick = useCallback((e: React.SyntheticEvent) => {
    const target = e.target as HTMLElement;
    if (target.dataset.entryId) {
      setExpandedEntries(prev => {
        const next = new Set(prev);
        next.add(target.dataset.entryId!);
        return next;
      });
    }
  }, []);

  return {
    output,
    setOutput,
    running,
    setRunning,
    isLoading,
    appendEntry,
    handleClear,
    handleOutputClick,
    expandedEntries,
    outputRef,
    handleScroll,
    sessionLoaded,
  };
}
