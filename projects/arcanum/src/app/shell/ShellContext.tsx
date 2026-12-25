import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useLayoutEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { createPortal } from 'react-dom';

// Use a layout effect in the browser so topbar meta is published before paint,
// falling back to useEffect where the DOM is unavailable.
const useIsomorphicLayoutEffect =
  globalThis.document === undefined ? useEffect : useLayoutEffect;

/**
 * Topbar metadata published by the active destination view. The shell renders
 * the destination label itself; views contribute the contextual subtitle/count
 * (e.g. "24 tracked", "5 open") and whether the topbar search box applies.
 */
export interface TopbarMeta {
  /** Optional title override. When set, the topbar shows this instead of the destination label. */
  title?: string;
  /** Contextual count/subtitle shown next to the destination title. */
  subtitle?: string;
  /** Whether the shared topbar search input is shown for this destination. */
  showSearch: boolean;
  /** Placeholder for the search input when shown. */
  searchPlaceholder?: string;
}

const DEFAULT_META: TopbarMeta = { showSearch: false };

interface ShellContextValue {
  searchQuery: string;
  setSearchQuery: (value: string) => void;
  topbarMeta: TopbarMeta;
  setTopbarMeta: (meta: TopbarMeta) => void;
  /** The header element that holds the active view's own actions, once mounted. */
  topbarSlot: HTMLElement | null;
  setTopbarSlot: (element: HTMLElement | null) => void;
}

const ShellContext = createContext<ShellContextValue | null>(null);

export function ShellProvider({ children }: Readonly<{ children: ReactNode }>) {
  const [searchQuery, setSearchQuery] = useState('');
  const [topbarMeta, setTopbarMeta] = useState<TopbarMeta>(DEFAULT_META);
  const [topbarSlot, setTopbarSlot] = useState<HTMLElement | null>(null);

  const value = useMemo<ShellContextValue>(
    () => ({
      searchQuery,
      setSearchQuery,
      topbarMeta,
      setTopbarMeta,
      topbarSlot,
      setTopbarSlot,
    }),
    [searchQuery, topbarMeta, topbarSlot],
  );

  return <ShellContext.Provider value={value}>{children}</ShellContext.Provider>;
}

export function useShell(): ShellContextValue {
  const ctx = useContext(ShellContext);
  if (!ctx) {
    throw new Error('useShell must be used within a ShellProvider');
  }
  return ctx;
}

/**
 * Hook for a destination view to publish its topbar metadata. Returns the
 * shared search query so the view can react to topbar search input.
 */
export function useTopbar(meta: TopbarMeta): {
  searchQuery: string;
  setSearchQuery: (value: string) => void;
} {
  const { setTopbarMeta, searchQuery, setSearchQuery } = useShell();
  const { title, subtitle, showSearch, searchPlaceholder } = meta;

  // Publish whenever the meta values change. Using primitive deps keeps this
  // from re-running on every render due to a new object identity.
  const publish = useCallback(() => {
    setTopbarMeta({ title, subtitle, showSearch, searchPlaceholder });
  }, [setTopbarMeta, title, subtitle, showSearch, searchPlaceholder]);

  useIsomorphicPublish(publish);

  return { searchQuery, setSearchQuery };
}

function useIsomorphicPublish(publish: () => void) {
  useIsomorphicLayoutEffect(() => {
    publish();
  }, [publish]);
}

/**
 * Renders a view's own actions in the panel header, next to the title. The
 * header owns the slot element; until it has mounted nothing is rendered.
 */
export function TopbarActions({ children }: Readonly<{ children: ReactNode }>) {
  const { topbarSlot } = useShell();
  return topbarSlot ? createPortal(children, topbarSlot) : null;
}
