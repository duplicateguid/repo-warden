import { useEffect, useRef, useState } from 'react';
import { LoaderCircle, RefreshCw, Sparkles } from 'lucide-react';
import { Button } from '@loom/ui/button';
import { Dialog, DialogContent, DialogHeader, DialogTitle } from '@loom/ui/dialog';
import { api } from '../api/client';

const LAST_KNOWN_VERSION_KEY = 'arcanum-last-known-version';
const RELEASE_NOTES_UNAVAILABLE = 'Release notes unavailable.';

function renderReleaseNotes(loadingNotes: boolean, releaseNotes: string | null) {
  if (loadingNotes) {
    return (
      <div className="flex items-center gap-2 text-[var(--arc-text-secondary)]">
        <LoaderCircle className="h-4 w-4 animate-spin text-[var(--arc-accent-cyan)]" />
        Loading release notes...
      </div>
    );
  }
  if (releaseNotes) {
    return <pre className="whitespace-pre-wrap break-words font-sans text-sm text-[var(--arc-text-secondary)]">{releaseNotes}</pre>;
  }
  return RELEASE_NOTES_UNAVAILABLE;
}

interface UpdateBannerProps {
  isStale: boolean;
  serverVersion: string | null;
  buildVersion: string;
}

export function UpdateBanner({ isStale, serverVersion, buildVersion }: Readonly<UpdateBannerProps>) {
  const [showWhatsNew, setShowWhatsNew] = useState(false);
  const [releaseNotes, setReleaseNotes] = useState<string | null>(null);
  const [loadingNotes, setLoadingNotes] = useState(false);
  const handledVersionRef = useRef<string | null>(null);

  useEffect(() => {
    if (!buildVersion || isStale || handledVersionRef.current === buildVersion) {
      return;
    }

    handledVersionRef.current = buildVersion;

    try {
      const previousVersion = localStorage.getItem(LAST_KNOWN_VERSION_KEY);
      if (previousVersion && previousVersion !== buildVersion) {
        setShowWhatsNew(true);
      }
      localStorage.setItem(LAST_KNOWN_VERSION_KEY, buildVersion);
    } catch {
      // Ignore storage issues.
    }
  }, [buildVersion, isStale]);

  useEffect(() => {
    if (!showWhatsNew || !buildVersion) {
      return;
    }

    let cancelled = false;
    setLoadingNotes(true);
    setReleaseNotes(null);

    api.getChangelog(buildVersion)
      .then((res) => {
        if (!cancelled) {
          setReleaseNotes(res.body);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setReleaseNotes(null);
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoadingNotes(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [showWhatsNew, buildVersion]);

  return (
    <>
      {/*
       * The banner stays mounted so it can slide in, which means the collapsed
       * state is still in the DOM — and its Refresh button used to be the first
       * thing Tab reached, parked off-screen at y ≈ -26. `inert` takes the whole
       * subtree out of the tab order and the accessibility tree while collapsed;
       * `role="status"` announces the message once it actually arrives.
       * `aria-hidden` rides along because inert is newer than the screen
       * readers this has to work with.
       */}
      <div
        role="status"
        aria-live="polite"
        aria-label="Application update"
        aria-hidden={isStale ? undefined : true}
        inert={!isStale}
        className={`sticky top-0 z-50 overflow-hidden transition-all duration-300 ease-out ${
          isStale ? 'max-h-24 translate-y-0 opacity-100' : 'pointer-events-none max-h-0 -translate-y-2 opacity-0'
        }`}
      >
        <div className="border-b border-[var(--arc-accent-cyan)]/20 bg-[linear-gradient(90deg,rgba(122,162,247,0.14),rgba(125,207,255,0.08))] backdrop-blur-md">
          <div className="mx-auto flex max-w-7xl items-center justify-between gap-4 px-6 py-3 text-sm text-[var(--arc-text-primary)]">
            <div className="flex items-center gap-3">
              <div className="flex h-8 w-8 items-center justify-center rounded-full bg-[var(--arc-accent-cyan)]/12 text-[var(--arc-accent-cyan)] ring-1 ring-[var(--arc-accent-cyan)]/20">
                <RefreshCw className="h-4 w-4" aria-hidden="true" />
              </div>
              <p>
                Arcanum has been updated to <span className="font-semibold text-[var(--arc-accent-cyan)]">v{serverVersion}</span>. Refresh to load the new version.
              </p>
            </div>
            <Button
              type="button"
              onClick={() => globalThis.location.reload()}
              className="shrink-0 border border-[var(--arc-accent-cyan)]/30 bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] hover:bg-[var(--arc-accent-cyan)]/25"
            >
              Refresh
            </Button>
          </div>
        </div>
      </div>

      <Dialog open={showWhatsNew} onOpenChange={setShowWhatsNew}>
        <DialogContent className="sm:max-w-md bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)]">
          <DialogHeader>
            <DialogTitle className="flex items-center gap-2 text-[var(--arc-text-primary)]">
              <Sparkles className="h-5 w-5 text-[var(--arc-accent-cyan)]" />
              What's New in v{buildVersion}
            </DialogTitle>
          </DialogHeader>
          <div className="space-y-3 text-sm">
            <p className="text-[var(--arc-text-secondary)]">Arcanum was updated successfully.</p>
            <div className="rounded-md border border-[var(--arc-border)] bg-[var(--arc-bg-surface)]/80 p-3 text-[var(--arc-text-muted)]">
              {renderReleaseNotes(loadingNotes, releaseNotes)}
            </div>
            <div className="flex justify-end">
              <Button type="button" onClick={() => setShowWhatsNew(false)}>
                Got it
              </Button>
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
