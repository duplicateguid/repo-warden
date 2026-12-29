import { Lock } from 'lucide-react';
import type { Repository } from './repoCardTypes';
import { ACCENT_BORDER, BADGE_SKIN } from '../lib/controls';
import { BLOCKED_LABEL, firstFiles, syncBlockText } from '../lib/syncBlock';

/**
 * Everything known about why a repository cannot be synced, on its page. Nothing
 * when it can. Once the changes are gone, the detail and files are marked as past.
 */
export function SyncBlockPanel({ repo }: Readonly<{ repo: Repository }>) {
  const block = repo.syncBlocked;
  const text = syncBlockText(repo);
  if (!block || !text) return null;
  const { shown, more } = firstFiles(block, block.files.length);
  return (
    <section aria-label={BLOCKED_LABEL} className={`space-y-2 rounded-sm border-2 p-3 text-xs ${ACCENT_BORDER.red} ${BADGE_SKIN.red}`}>
      <h3 className="flex items-center gap-1.5 text-sm font-semibold">
        <Lock aria-hidden="true" className="h-4 w-4 shrink-0" />
        {BLOCKED_LABEL}: {text.headline}
      </h3>
      <p className="font-medium">{text.action}</p>
      {text.gone && <p>When the sync stopped:</p>}
      <p className="whitespace-pre-wrap break-words">{block.detail}</p>
      {shown.length > 0 && (
        <ul aria-label="Files" className="list-disc space-y-0.5 pl-4 font-mono">
          {shown.map((path) => <li key={path} className="break-all">{path}</li>)}
          {more > 0 && <li className="list-none">and {more} more</li>}
        </ul>
      )}
      <p title={new Date(block.since).toLocaleString()}>{text.since}</p>
    </section>
  );
}
