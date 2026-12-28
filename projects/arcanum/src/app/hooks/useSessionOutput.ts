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

/**
 * Custom hook that encapsulates the full session ↔ output lifecycle.
 * Handles: load, seed, expand/collapse, auto-scroll, scroll save/restore, clear.
 *
 * Any tab that displays session-backed command output can use this hook
 * instead of reimplementing the same 8+ effects.
 */
export function useSessionOutput({ repoId, tabName, onSessionSeed }: UseSessionOutputOptions): UseSessionOutputReturn {
  const { session, isLoading, loadSession, appendEntry, clearSession } = useSession(repoId);
  const [output, setOutput] = useState<OutputLine[]>([]);
  const [running, setRunning] = useState(false);
  const [expandedEntries, setExpandedEntries] = useState<Set<string>>(new Set());
  const outputRef = useRef<HTMLDivElement>(null);
  const sessionLoaded = useRef(false);

  const scrollKey = `${repoId}-${tabName}`;

  // Load session on mount
  useEffect(() => {
    loadSession();
  }, [loadSession]);

  // Keep asking while a failed load leaves the panel without its history. Not
  // while a command runs: seeding would replace the lines it has streamed.
  useEffect(() => {
    if (session || running) return;
    const timer = setInterval(() => void loadSession(), RETRY_POLL_MS);
    return () => clearInterval(timer);
  }, [session, running, loadSession]);

  // Seed output from session when it first arrives
  useEffect(() => {
    if (session && !sessionLoaded.current) {
      sessionLoaded.current = true;
      const entries = session.entries || [];
      const filtered = entries.filter(e => e.tab === tabName);
      const historicalOutput = sessionEntriesToOutput(filtered, expandedEntries);
      if (historicalOutput.length > 0) {
        setOutput(historicalOutput);
      }
      onSessionSeed?.(filtered);
    }
    // onSessionSeed is intentionally excluded — stable reference expected from caller
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [session]);

  // Re-render when expandedEntries changes (collapse toggle)
  useEffect(() => {
    if (session && sessionLoaded.current) {
      const entries = session.entries || [];
      const filtered = entries.filter(e => e.tab === tabName);
      const historicalOutput = sessionEntriesToOutput(filtered, expandedEntries);
      const freshOutput = sessionEntriesToOutput(filtered, new Set());
      // Preserve any live output appended after session load
      if (output.length > freshOutput.length) {
        const liveLines = output.slice(freshOutput.length);
        setOutput([...historicalOutput, ...liveLines]);
      } else {
        setOutput(historicalOutput);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [expandedEntries]);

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
