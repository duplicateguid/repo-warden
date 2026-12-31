import { useCallback, useEffect, useRef } from 'react';
import { useSearchParams } from 'react-router';
import {
  parseFamiliarsParams,
  withFamiliarsParams,
  type FamiliarsLinkFields,
} from '../../components/familiar/familiarsLink';
import { useShell } from '../../shell/ShellContext';

/**
 * The Familiars page's filters, read from the URL and written back to it with
 * `replace`, so that Back leaves the page.
 */
export function useFamiliarsParams() {
  const [params, setParams] = useSearchParams();
  const set = useCallback(
    (fields: FamiliarsLinkFields) => setParams(withFamiliarsParams(params, fields), { replace: true }),
    [params, setParams],
  );
  return { ...parseFamiliarsParams(params), set };
}

/**
 * Keeps the shell's search box and the `q` parameter the same: the box follows
 * the URL, on arrival and whenever it changes, and typing writes the URL.
 */
export function useSearchInUrl(q: string, set: (fields: FamiliarsLinkFields) => void): void {
  const { searchQuery, setSearchQuery } = useShell();
  const seenQ = useRef<string | null>(null);
  const seenBox = useRef(searchQuery);
  useEffect(() => {
    const urlChanged = q !== seenQ.current;
    const typed = searchQuery !== seenBox.current;
    seenQ.current = q;
    seenBox.current = searchQuery;
    if (searchQuery === q) return;
    if (urlChanged) setSearchQuery(q);
    else if (typed) set({ q: searchQuery });
  }, [q, searchQuery, set, setSearchQuery]);
}
