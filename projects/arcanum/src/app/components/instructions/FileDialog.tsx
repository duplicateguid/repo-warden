/**
 * One instruction file, read only, over the page: rendered or as its source.
 * Editing happens in the user's editor; on the way back the content is read
 * again. A long file can be shortened from here, as from the details pane.
 */
import { useCallback, useEffect, useRef, useState } from 'react';
import { X } from 'lucide-react';
import { Dialog, DialogContent, DialogTitle } from '@loom/ui/dialog';
import { api, type InstructionFile, type InstructionsReport } from '../../api/client';
import { formatRelativeTime } from '../../lib/relativeTime';
import { Markdown } from '../Markdown';
import { OpenInEditorButton } from '../OpenInEditorButton';
import { ToolBadges } from './cells';
import { aboutTokens, LOADS_LABELS } from './instructionRows';
import { ShortenFile, type PaneActions } from './PassActions';
import { PassRun } from './PassRun';
import { useFileContent } from './useFileContent';

export const UNLISTED_TITLE = 'Instruction file';
export const CLOSE_LABEL = 'Close';
export const LOADING_CONTENT = 'Reading the file…';
export const TRUNCATED_NOTE = 'The file is too long to show in full: this is its first 256 KB.';
export const BODY_LABEL = 'File content';

const VIEWS = ['Rendered', 'Source'] as const;
type View = (typeof VIEWS)[number];

const MUTED = 'text-[var(--arc-text-muted)]';
const FRONTMATTER = /^---\r?\n[\s\S]*?\r?\n---[ \t]*(\r?\n|$)/;
const TABLE_CLASS =
  '[&_table]:w-full [&_td]:border-b [&_td]:border-[var(--arc-border)] [&_td]:px-2 [&_td]:py-1 [&_td]:text-left [&_td]:align-top ' +
  '[&_th]:border-b [&_th]:border-[var(--arc-border)] [&_th]:px-2 [&_th]:py-1 [&_th]:text-left [&_th]:text-[var(--arc-text-primary)]';

/** `~/.claude · loads always · about 1,450 tokens · changed 2d ago`. */
function facts({ dir, loads, patterns, tokens, modifiedAt }: InstructionFile): string {
  const when = loads === 'paths' && patterns.length > 0 ? `: ${patterns.join(', ')}` : '';
  // The server's zero time, as of a dangling link, is not a date.
  const changed = Date.parse(modifiedAt) > 0 ? `changed ${formatRelativeTime(modifiedAt)}` : '';
  return [dir, `loads ${LOADS_LABELS[loads].toLowerCase()}${when}`, `${aboutTokens(tokens)} tokens`, changed]
    .filter(Boolean)
    .join(' · ');
}

/** The button that opened the file, or the one for it that has replaced it. */
function fileButton(opener: HTMLElement | null, id: string): HTMLElement | undefined {
  if (opener?.isConnected && opener.dataset.file === id) return opener;
  return Array.from(document.querySelectorAll<HTMLElement>('[data-file]')).find((each) => each.dataset.file === id);
}

function ViewToggle({ view, onChange }: Readonly<{ view: View; onChange: (view: View) => void }>) {
  return (
    <div role="group" aria-label="View" className="inline-flex rounded-md border border-[var(--arc-border)] p-px">
      {VIEWS.map((each) => (
        <button
          key={each}
          type="button"
          aria-pressed={view === each}
          onClick={() => onChange(each)}
          className="h-6 rounded px-2.5 text-xs text-[var(--arc-text-secondary)] aria-pressed:bg-[var(--arc-bg-hover)] aria-pressed:text-[var(--arc-text-primary)]"
        >
          {each}
        </button>
      ))}
    </div>
  );
}

function Content({ content, view }: Readonly<{ content: string; view: View }>) {
  if (view === 'Source') {
    return <pre className="whitespace-pre-wrap break-words font-mono text-xs text-[var(--arc-text-primary)]">{content}</pre>;
  }
  return (
    <div className={TABLE_CLASS}>
      <Markdown untrusted>{content.replace(FRONTMATTER, '')}</Markdown>
    </div>
  );
}

function Body({ data, error, view }: Readonly<Pick<ReturnType<typeof useFileContent>, 'data' | 'error'> & { view: View }>) {
  if (error) {
    return (
      <p role="alert" className="text-sm text-[var(--arc-text-primary)]">
        {error}
      </p>
    );
  }
  if (!data) return <p className={`text-sm ${MUTED}`}>{LOADING_CONTENT}</p>;
  return (
    <>
      {data.truncated && <p className={`mb-2 text-xs ${MUTED}`}>{TRUNCATED_NOTE}</p>}
      <Content content={data.content} view={view} />
    </>
  );
}

/** Reads the content again on each return to the window, once `watch` was called. */
function useReloadOnReturn(reload: () => void): () => void {
  const watching = useRef(false);
  useEffect(() => {
    const onFocus = () => watching.current && reload();
    window.addEventListener('focus', onFocus);
    return () => window.removeEventListener('focus', onFocus);
  }, [reload]);
  return useCallback(() => {
    watching.current = true;
  }, []);
}

/** What shortening a file needs. */
interface Shortening {
  report: InstructionsReport;
  actions: PaneActions;
}

interface FileModalProps {
  id: string;
  file?: InstructionFile;
  onClose: () => void;
  onEdit?: () => void;
  shorten?: Shortening;
}

/** The pass that works on this file, which the pane shows out of sight behind the dialog. */
function OwnPass({ id, report, actions }: Readonly<Shortening & { id: string }>) {
  if (actions.pass.pass?.fileId !== id) return null;
  return (
    <div className="max-h-[40%] shrink-0 overflow-y-auto border-b border-[var(--arc-border)] px-4 pb-2.5 text-xs">
      <PassRun report={report} passes={actions.pass} />
    </div>
  );
}

function FileModal({ id, file, onClose, onEdit, shorten }: Readonly<FileModalProps>) {
  const [view, setView] = useState<View>('Rendered');
  const { data, error, reload } = useFileContent(id);
  const watchForReturn = useReloadOnReturn(reload);
  const opener = useRef<HTMLElement | null>(null);

  const openInEditor = () => {
    watchForReturn();
    onEdit?.();
    return api.openInstructionFile(id);
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent
        onOpenAutoFocus={() => {
          opener.current = document.activeElement as HTMLElement | null;
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          fileButton(opener.current, id)?.focus();
        }}
        // The primitive's own close button makes way for the one in the header.
        className="flex max-h-[calc(100vh-7rem)] flex-col gap-0 p-0 text-[13px] sm:max-w-[780px] bg-[var(--arc-bg-deep)] border-[var(--arc-border)] text-[var(--arc-text-primary)] [&>button]:hidden"
      >
        <div className="flex flex-wrap items-center gap-x-2.5 gap-y-2 border-b border-[var(--arc-border)] px-4 py-3">
          {file && <ToolBadges tools={file.tools} />}
          <div className="min-w-0 flex-1 basis-40">
            <DialogTitle className="break-words text-[15px] leading-5">{file?.name ?? UNLISTED_TITLE}</DialogTitle>
            {file && (
              <p className={`break-words text-[11.5px] ${MUTED}`}>
                {facts(file)}
              </p>
            )}
          </div>
          <ViewToggle view={view} onChange={setView} />
          {shorten && file && <ShortenFile {...shorten} file={file} inline />}
          <OpenInEditorButton open={openInEditor} />
          <button
            type="button"
            onClick={onClose}
            aria-label={CLOSE_LABEL}
            title={CLOSE_LABEL}
            className="ml-auto flex h-[26px] w-[30px] items-center justify-center rounded-md border border-[var(--arc-border)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)]"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
        {shorten && <OwnPass id={id} {...shorten} />}
        {/* Focusable, so that the keyboard can scroll it. */}
        <div tabIndex={0} role="region" aria-label={BODY_LABEL} className="min-h-0 flex-1 overflow-auto px-5 py-3.5">
          <Body data={data} error={error} view={view} />
        </div>
        <div className={`flex flex-wrap justify-between gap-2 border-t border-[var(--arc-border)] px-4 py-2.5 text-[11.5px] ${MUTED}`}>
          <span className="min-w-0 break-all">
            {file?.linkTarget && (
              <>
                This file is a link. An edit changes <code className="text-[var(--arc-text-primary)]">{file.linkTarget}</code>.
              </>
            )}
          </span>
          <span className="ml-auto whitespace-nowrap">Esc to close</span>
        </div>
      </DialogContent>
    </Dialog>
  );
}

/** The dialog for the file the address names, if it names one. */
export function FileDialog({ files, fileId, ...props }: Readonly<{
  files: ReadonlyArray<InstructionFile>;
  fileId: string | null;
  onClose: () => void;
  /** Called when a file is opened in the editor. */
  onEdit?: () => void;
  /** Without it, no file can be shortened from the dialog. */
  shorten?: Shortening;
}>) {
  if (!fileId) return null;
  return <FileModal key={fileId} id={fileId} file={files.find((each) => each.id === fileId)} {...props} />;
}
