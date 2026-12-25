import { useEffect, useState } from 'react';
import { ExternalLink, LoaderCircle, X } from 'lucide-react';
import { Button } from '@loom/ui/button';
import { api } from '../api/client';
import { Markdown } from './Markdown';

const RELEASE_NOTES_UNAVAILABLE = 'Release notes unavailable.';
const RELEASES_BASE_URL = 'https://github.com/duplicateguid/repo-warden/releases/tag';

/** Builds the exact GitHub release tag (e.g. `v0.40.1`) for a version, tolerating
 * an already-`v`-prefixed input. The changelog endpoint and release URL both key
 * off this tag, so they must agree with GitHub's actual tag names. */
export function releaseTagForVersion(version: string): string {
  return `v${version.replace(/^v/i, '')}`;
}

/** Public so tests (and any future caller) can build the same GitHub release link. */
export function releaseUrlForVersion(version: string): string {
  return `${RELEASES_BASE_URL}/${releaseTagForVersion(version)}`;
}

function renderBody(loading: boolean, hasError: boolean, body: string | null) {
  if (loading) {
    return (
      <div className="flex items-center gap-2 text-sm text-[var(--arc-text-secondary)]">
        <LoaderCircle className="h-4 w-4 animate-spin text-[var(--arc-accent-cyan)]" />
        Loading release notes...
      </div>
    );
  }
  if (hasError || !body) {
    return <p className="text-sm text-[var(--arc-text-muted)]">{RELEASE_NOTES_UNAVAILABLE}</p>;
  }
  return <Markdown>{body}</Markdown>;
}

export interface ReleaseNotesPaneProps {
  version: string;
  onClose: () => void;
}

/**
 * Split-pane panel shown to the right of Settings when the bottom-left
 * version number is clicked. Fetches the changelog body for the current
 * build via `api.getChangelog` and links out to the GitHub release.
 */
export function ReleaseNotesPane({ version, onClose }: Readonly<ReleaseNotesPaneProps>) {
  const [body, setBody] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [hasError, setHasError] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setHasError(false);
    setBody(null);

    api.getChangelog(releaseTagForVersion(version))
      .then((res) => {
        if (!cancelled) setBody(res.body);
      })
      .catch(() => {
        if (!cancelled) setHasError(true);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [version]);

  return (
    <div
      data-testid="release-notes-pane"
      className="flex h-full w-80 shrink-0 flex-col border-l border-[var(--arc-border)] bg-[var(--arc-bg-surface)]/60 backdrop-blur-sm"
    >
      <div className="flex items-center justify-between border-b border-[var(--arc-border)]/50 px-4 py-3">
        <h2 className="text-sm font-semibold text-[var(--arc-text-primary)]">Release Notes · v{version}</h2>
        <Button
          type="button"
          variant="ghost"
          size="icon"
          onClick={onClose}
          aria-label="Close release notes"
          className="h-7 w-7 text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)]"
        >
          <X className="h-4 w-4" />
        </Button>
      </div>
      <div className="flex-1 min-h-0 overflow-y-auto px-4 py-3">
        {renderBody(loading, hasError, body)}
      </div>
      <div className="border-t border-[var(--arc-border)]/50 px-4 py-3">
        <a
          href={releaseUrlForVersion(version)}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-1.5 text-xs font-medium text-[var(--arc-accent-cyan)] hover:underline"
        >
          <ExternalLink className="h-3.5 w-3.5" />
          View on GitHub
        </a>
      </div>
    </div>
  );
}
