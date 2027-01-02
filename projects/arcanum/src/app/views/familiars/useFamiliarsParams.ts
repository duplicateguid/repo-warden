import { useCallback, useEffect, useRef } from 'react';
import { useLocation, useNavigate, useSearchParams } from 'react-router';
import {
  parseFamiliarsParams,
  withFamiliarsParams,
  type FamiliarsLinkFields,
} from '../../components/familiar/familiarsLink';
import { useShell } from '../../shell/ShellContext';

/** The dialogs of the page that the address opens. */
type DialogFields = Pick<FamiliarsLinkFields, 'file' | 'proposal'>;

const NO_DIALOG: DialogFields = { file: null, proposal: null };

/** Kept with a history entry that a dialog was opened in, over the page's own entry. */
interface DialogEntry {
  overPage: true;
}
const DIALOG_ENTRY: DialogEntry = { overPage: true };

const isDialogEntry = (state: unknown) => (state as Partial<DialogEntry> | null)?.overPage === true;

/**
 * The Familiars page's filters, read from the URL and written back to it with
 * `replace`, so that Back leaves the page. A dialog is an entry of its own, so
 * that Back closes it.
 */
export function useFamiliarsParams() {
  const [params, setParams] = useSearchParams();
  const navigate = useNavigate();
  const { state, key } = useLocation();
  const inDialog = isDialogEntry(state);
  // Going back takes a moment, and a second close meanwhile would leave the page.
  const closing = useRef(false);
  useEffect(() => {
    closing.current = false;
  }, [key]);

  const set = useCallback(
    (fields: FamiliarsLinkFields) => setParams(withFamiliarsParams(params, fields), { replace: true, state }),
    [params, setParams, state],
  );

  /** Opens a dialog, in place of one that is open. `page` is set for the page under it, and stays when it closes. */
  const openDialog = useCallback(
    (dialog: DialogFields, page: FamiliarsLinkFields = {}) => {
      const under = withFamiliarsParams(params, { ...page, ...NO_DIALOG });
      if (!inDialog) setParams(under, { replace: true, state });
      setParams(withFamiliarsParams(under, dialog), { replace: inDialog, state: DIALOG_ENTRY });
    },
    [params, setParams, state, inDialog],
  );

  /** Goes back to the page under the dialog. One that a link opened has none, so its entry becomes the page's. */
  const closeDialog = useCallback(() => {
    if (closing.current) return;
    if (!inDialog) {
      set(NO_DIALOG);
      return;
    }
    closing.current = true;
    void navigate(-1);
  }, [inDialog, navigate, set]);

  return { ...parseFamiliarsParams(params), set, openDialog, closeDialog };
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
