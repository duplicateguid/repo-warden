import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useLocation } from 'react-router';
import { useConfirmDialog } from '@loom/ui/confirm-dialog';
import { toast } from 'sonner';
import { api, type Cantrip, type CantripResult } from '../api/client';
import { CantripPalette } from '../components/CantripPalette';
import { refreshJobs } from '../components/jobs/jobStore';
import { trackFeature } from '../lib/usageTracking';
import {
  expandForTerminal,
  fleetEntries,
  needsProbe,
  partitionCantrips,
  repoIdFromPath,
  type PaletteEntry,
  fleetRunCommand,
} from '../lib/cantripPalette';
import { errorMessage } from '../lib/errorMessage';

const PALETTE_KEY = 'k';
const CARD_ATTRIBUTE = 'data-repo-card';
const CARD_SELECTOR = `[${CARD_ATTRIBUTE}]`;
const DESTRUCTIVE = 'destructive';

/** What the palette needs to know about a repository. */
export interface PaletteRepo {
  id: string;
  name: string;
  path: string;
  ecosystems?: string[];
}

interface CantripPaletteApi {
  /** Open the palette on one repository, or on every repository with null. */
  openPalette: (repoId: string | null) => void;
}

const CantripPaletteContext = createContext<CantripPaletteApi>({ openPalette: () => undefined });

/** Opens the cantrip palette. A no-op outside the provider. */
export function useCantripPalette(): CantripPaletteApi {
  return useContext(CantripPaletteContext);
}

function toastRunFailure(label: string, err: unknown): void {
  toast.error(`Failed to run "${label}": ${errorMessage(err)}`);
}

/**
 * Why a silent cantrip failed, or null when every run succeeded. The run
 * endpoint answers 200 even when the command exits non-zero, so the results
 * have to be read: the first line of output is usually the shell's own error.
 */
export function describeCantripFailure(results: CantripResult[] | undefined): string | null {
  const failed = (results ?? []).find((r) => r.exitCode !== 0 || Boolean(r.error));
  if (!failed) return null;
  const firstLine = failed.output?.trim().split('\n')[0];
  return failed.error || firstLine || `exit code ${failed.exitCode}`;
}

/** Ctrl+K or Cmd+K, the palette shortcut. */
export function isPaletteShortcut(e: Pick<KeyboardEvent, 'key' | 'ctrlKey' | 'metaKey'>): boolean {
  return (e.ctrlKey || e.metaKey) && e.key.toLowerCase() === PALETTE_KEY;
}

/** The repository whose card contains this element, if any. */
export function cardRepoId(element: Element | null | undefined): string | null {
  return element?.closest(CARD_SELECTOR)?.getAttribute(CARD_ATTRIBUTE) || null;
}

/**
 * The repository the shortcut should start on: the card holding keyboard
 * focus, else the card under the pointer, else the repository whose page is
 * open. Null means every repository.
 */
export function shortcutTarget(focused: Element | null, hoveredId: string | null, pathname: string): string | null {
  return cardRepoId(focused) ?? hoveredId ?? repoIdFromPath(pathname);
}

/**
 * Run a silent cantrip through the daemon and report how it went, or, where it
 * runs as a background job, that it has started.
 */
async function runSilently(name: string, label: string, repoPath: string): Promise<void> {
  try {
    const { results, jobs } = await api.runCantrip(name, repoPath);
    const failure = describeCantripFailure(results);
    if (failure) {
      toast.error(`"${label}" failed: ${failure}`);
      return;
    }
    if (jobs?.length) {
      // No event says that a job started.
      void refreshJobs();
      toast.success(`Started "${label}". Follow it in the jobs tray.`);
      return;
    }
    toast.success(`Ran "${label}"`);
  } catch (err) {
    toastRunFailure(label, err);
  }
}

/** Which conditions hold for a repository, asked for when the palette opens on it. */
function useAvailability(repo: PaletteRepo | undefined, cantrips: Record<string, Cantrip>, open: boolean) {
  const [availability, setAvailability] = useState<Record<string, boolean>>({});
  const path = repo?.path;
  const probe = useMemo(() => Boolean(repo) && needsProbe(cantrips, repo?.ecosystems), [cantrips, repo]);

  // A failed probe leaves every cantrip listed rather than hiding ones that may work.
  useEffect(() => {
    setAvailability({});
    if (!open || !probe || !path) return;
    let current = true;
    api.checkCantripAvailability(path)
      .then((res) => { if (current) setAvailability(res.availability); })
      .catch(() => undefined);
    return () => { current = false; };
  }, [open, probe, path]);

  return availability;
}

interface CantripPaletteProviderProps {
  repos: PaletteRepo[];
  cantrips: Record<string, Cantrip>;
  onRunInTerminal: (repoId: string, command: string) => void;
  onRunFleet: (command: string) => void;
  onRepoDeleted: () => void;
  children: ReactNode;
}

/**
 * Owns the one cantrip palette. Ctrl+K opens it from anywhere: on the fleet
 * cantrips for every repository, or on a repository when a card is focused or
 * hovered or a repository's page is open. The target can be changed inside
 * the palette.
 */
export function CantripPaletteProvider({
  repos, cantrips, onRunInTerminal, onRunFleet, onRepoDeleted, children,
}: Readonly<CantripPaletteProviderProps>) {
  const [open, setOpen] = useState(false);
  const [targetId, setTargetId] = useState<string | null>(null);
  const [confirmDialog, confirm] = useConfirmDialog();
  const { pathname } = useLocation();

  const repo = useMemo(() => repos.find((r) => r.id === targetId), [repos, targetId]);
  const availability = useAvailability(repo, cantrips, open);

  const { runnable, hidden } = useMemo(
    () => (repo
      ? partitionCantrips(cantrips, repo.ecosystems, availability)
      : { runnable: fleetEntries(cantrips), hidden: [] }),
    [cantrips, repo, availability],
  );

  const openPalette = useCallback((repoId: string | null) => {
    setTargetId(repoId);
    setOpen(true);
    trackFeature('Cantrip palette opened');
  }, []);
  const contextValue = useMemo(() => ({ openPalette }), [openPalette]);

  // The card under the pointer is tracked with events, because `:hover` is
  // only refreshed when the mouse next moves. The key listener runs in the
  // capture phase so a focused control cannot swallow the key first.
  const hoveredId = useRef<string | null>(null);
  useEffect(() => {
    const onPointer = (e: PointerEvent) => {
      hoveredId.current = e.target instanceof Element ? cardRepoId(e.target) : null;
    };
    const onKey = (e: KeyboardEvent) => {
      if (!isPaletteShortcut(e)) return;
      e.preventDefault();
      e.stopPropagation();
      openPalette(shortcutTarget(document.activeElement, hoveredId.current, pathname));
    };
    document.addEventListener('pointerover', onPointer);
    window.addEventListener('keydown', onKey, true);
    return () => {
      document.removeEventListener('pointerover', onPointer);
      window.removeEventListener('keydown', onKey, true);
    };
  }, [openPalette, pathname]);

  const runInTerminal = (target: PaletteRepo, run: string, label: string) => {
    try {
      const command = expandForTerminal(run, target.path);
      requestAnimationFrame(() => onRunInTerminal(target.id, command));
    } catch (err) {
      toastRunFailure(label, err);
    }
  };

  const handleRun = async ({ name, cantrip, label }: PaletteEntry) => {
    if (cantrip.confirm) {
      const confirmed = await confirm({
        title: repo ? 'Run cantrip' : 'Run fleet cantrip',
        description: repo ? `Run "${label}" on ${repo.name}?` : `Run "${label}" across ALL repos?`,
        confirmLabel: 'Run',
        variant: DESTRUCTIVE,
      });
      if (!confirmed) return;
    }

    setOpen(false);

    // Defer terminal runs so the palette fully closes first, preventing
    // Radix dismiss events from closing the terminal that opens next.
    if (!repo) {
      requestAnimationFrame(() => onRunFleet(fleetRunCommand(name, cantrip.confirm)));
    } else if (cantrip.output === 'terminal') {
      runInTerminal(repo, cantrip.run, label);
    } else {
      await runSilently(name, label, repo.path);
    }
  };

  const handleDeleteRepo = async (target: PaletteRepo) => {
    const confirmed = await confirm({
      title: 'Delete Repository',
      description: `This will permanently delete "${target.name}" from disk and remove it from Arcanum. This cannot be undone.`,
      confirmLabel: 'Delete Forever',
      variant: DESTRUCTIVE,
    });
    if (!confirmed) return;
    setOpen(false);
    try {
      await api.deleteRepo(target.id);
      onRepoDeleted();
    } catch (err) {
      // The server says why it refused, such as an agent at work in the repository.
      toast.error(`Failed to delete "${target.name}": ${errorMessage(err)}`, { duration: Infinity });
    }
  };

  return (
    <CantripPaletteContext.Provider value={contextValue}>
      {children}
      {confirmDialog}
      {open && (
        <CantripPalette
          open={open}
          onOpenChange={setOpen}
          target={repo ?? null}
          targets={repos}
          onTargetChange={setTargetId}
          runnable={runnable}
          hidden={hidden}
          onRun={handleRun}
          onDeleteRepo={repo ? () => handleDeleteRepo(repo) : undefined}
        />
      )}
    </CantripPaletteContext.Provider>
  );
}
