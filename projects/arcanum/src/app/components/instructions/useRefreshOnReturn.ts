import { useCallback, useEffect, useRef } from 'react';

/**
 * Returns `watch`: the next time the window gains focus after it was called,
 * `refresh` runs, once.
 */
export function useRefreshOnReturn(refresh: () => unknown): () => void {
  const watching = useRef(false);
  useEffect(() => {
    const onFocus = () => {
      if (!watching.current) return;
      watching.current = false;
      void refresh();
    };
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  }, [refresh]);
  return useCallback(() => {
    watching.current = true;
  }, []);
}
