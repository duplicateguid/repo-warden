import { useMemo, useState, useEffect, useCallback, type ReactNode, type RefObject } from 'react';
import { Loader2, Trash2, Copy, Terminal, Hash, WrapText, Search } from 'lucide-react';
import { useVirtualizer } from '@tanstack/react-virtual';
import Convert from 'ansi-to-html';
import { toast } from 'sonner';
import { type OutputLine, escapeHtml, lineColor, linkifyHtml, groupOutputBlocks, MONO_FONT } from '../lib/session-output';
import { TerminalSearch, highlightMatches } from './TerminalSearch';

interface SessionOutputPaneProps {
  output: OutputLine[];
  running: boolean;
  /** Show loading skeleton when true and output is empty */
  isLoading?: boolean;
  /** Content shown when output is empty and not loading */
  emptyMessage: ReactNode;
  /** Click handler for collapsed region expand */
  onExpand?: (e: React.SyntheticEvent) => void;
  /** Scroll handler for position saving */
  onScroll?: () => void;
  /** Ref for the scrollable output container */
  outputRef?: RefObject<HTMLDivElement | null>;
  /** If provided, renders a footer bar with a clear history button */
  onClear?: () => void;
}

/**
 * Reusable output rendering component for any tab that displays command output.
 * Features: ANSI colors, virtual scrolling, search, copy, line numbers,
 * horizontal scroll toggle, timestamps, smart links, keyboard shortcuts.
 */
export function SessionOutputPane({
  output,
  running,
  isLoading = false,
  emptyMessage,
  onExpand,
  onScroll,
  outputRef,
  onClear,
}: Readonly<SessionOutputPaneProps>) {
  const ansiConverter = useMemo(() => new Convert({ fg: 'var(--arc-text-secondary)', bg: 'var(--arc-bg-deep)', newline: false, escapeXML: true }), []);
  const [showLineNumbers, setShowLineNumbers] = useState(() => localStorage.getItem('arc-line-numbers') === 'true');
  const [wordWrap, setWordWrap] = useState(() => localStorage.getItem('arc-word-wrap') !== 'false');
  const [searchOpen, setSearchOpen] = useState(false);
  const [searchQuery, setSearchQuery] = useState('');
  const searchCaseSensitive = false;

  const blocks = useMemo(() => groupOutputBlocks(output), [output]);
  const outputTexts = useMemo(() => output.map(l => l.text), [output]);

  // Persist preferences
  useEffect(() => { localStorage.setItem('arc-line-numbers', String(showLineNumbers)); }, [showLineNumbers]);
  useEffect(() => { localStorage.setItem('arc-word-wrap', String(wordWrap)); }, [wordWrap]);

  // Virtual scrolling
  const parentRef = outputRef;
  const virtualizer = useVirtualizer({
    count: output.length,
    getScrollElement: () => parentRef?.current ?? null,
    estimateSize: () => 20,
    overscan: 30,
  });

  // Auto-scroll when running
  useEffect(() => {
    if (running && output.length > 0) {
      virtualizer.scrollToIndex(output.length - 1, { align: 'end' });
    }
  }, [output.length, running, virtualizer]);

  // Propagate scroll events for position saving
  useEffect(() => {
    const el = parentRef?.current;
    if (!el || !onScroll) return;
    el.addEventListener('scroll', onScroll);
    return () => el.removeEventListener('scroll', onScroll);
  }, [parentRef, onScroll]);

  // Keyboard shortcuts
  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key === 'k') {
        e.preventDefault();
        setSearchOpen(true);
      }
      if ((e.ctrlKey || e.metaKey) && e.key === 'l') {
        e.preventDefault();
        onClear?.();
      }
    };
    globalThis.addEventListener('keydown', handler);
    return () => globalThis.removeEventListener('keydown', handler);
  }, [onClear]);

  const handleSearchNavigate = useCallback((lineIndex: number) => {
    virtualizer.scrollToIndex(lineIndex, { align: 'center' });
  }, [virtualizer]);

  const handleSearchClose = useCallback(() => {
    setSearchOpen(false);
    setSearchQuery('');
  }, []);

  const copyBlock = useCallback(async (blockIndex: number) => {
    const block = blocks[blockIndex];
    if (!block) return;
    const lines = output.slice(block.startIndex, block.endIndex + 1).map(l => l.text).join('\n');
    await navigator.clipboard.writeText(lines);
    toast.success('Copied to clipboard');
  }, [blocks, output]);

  const copyCommand = useCallback(async (blockIndex: number) => {
    const block = blocks[blockIndex];
    if (!block) return;
    const cmd = block.commandText.replace(/^\$ /, '');
    await navigator.clipboard.writeText(cmd);
    toast.success('Command copied');
  }, [blocks]);

  // Map each line index to its block index for hover detection
  const lineBlockMap = useMemo(() => {
    const map = new Map<number, number>();
    blocks.forEach((block, bi) => {
      for (let i = block.startIndex; i <= block.endIndex; i++) {
        map.set(i, bi);
      }
    });
    return map;
  }, [blocks]);

  const renderLine = useCallback((line: OutputLine) => {
    if (line.stream === 'collapsed') {
      const match = /\[([^\]]{1,256})\]$/.exec(line.text);
      const entryId = match?.[1] ?? '';
      const displayText = line.text.replace(/ \[[^\]]{1,256}\]$/, '');
      return (
        <button
          type="button"
          className={`${lineColor(line.stream)} block w-full text-left ${wordWrap ? 'whitespace-pre-wrap break-all' : 'whitespace-pre'}`}
          data-entry-id={entryId}
          onClick={onExpand}
        >
          {displayText}
        </button>
      );
    }

    const isPlainStream = line.stream === 'command' || line.stream === 'success'
      || line.stream === 'error' || line.stream === 'separator' || line.stream === 'trimmed';

    let html = isPlainStream ? escapeHtml(line.text) : ansiConverter.toHtml(line.text);
    html = linkifyHtml(html);

    if (searchQuery) {
      html = highlightMatches(html, searchQuery, searchCaseSensitive);
    }

    return (
      <div className="flex items-start gap-0">
        {line.timestamp && (
          <span className="text-[var(--arc-text-muted)] text-[9px] mr-2 select-none shrink-0 opacity-60 tabular-nums">
            {line.timestamp}
          </span>
        )}
        <div
          className={`${lineColor(line.stream)} ${wordWrap ? 'whitespace-pre-wrap break-all' : 'whitespace-pre'} flex-1 min-w-0`}
          dangerouslySetInnerHTML={{ __html: html }}
        />
      </div>
    );
  }, [ansiConverter, wordWrap, onExpand, searchQuery, searchCaseSensitive]);

  const hasOutput = output.length > 0;

  return (
    <>
      {/* Toolbar */}
      {hasOutput && (
        <div className="flex items-center gap-1 px-3 py-1 border-b border-[var(--arc-border)] bg-[var(--arc-bg-alt)]">
          <button
            onClick={() => setSearchOpen(!searchOpen)}
            className={`p-1 rounded-sm transition-colors ${searchOpen ? 'text-[var(--arc-accent-cyan)]' : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)]'}`}
            title="Search (Ctrl+K)"
          >
            <Search className="w-3 h-3" />
          </button>
          <button
            onClick={() => setShowLineNumbers(!showLineNumbers)}
            className={`p-1 rounded-sm transition-colors ${showLineNumbers ? 'text-[var(--arc-accent-cyan)]' : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)]'}`}
            title="Toggle line numbers"
          >
            <Hash className="w-3 h-3" />
          </button>
          <button
            onClick={() => setWordWrap(!wordWrap)}
            className={`p-1 rounded-sm transition-colors ${wordWrap ? 'text-[var(--arc-accent-cyan)]' : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)]'}`}
            title="Toggle word wrap"
          >
            <WrapText className="w-3 h-3" />
          </button>
          <div className="flex-1" />
          <span className="text-[9px] text-[var(--arc-text-muted)] tabular-nums select-none">
            {output.length} lines
          </span>
          {onClear && !running && (
            <button
              onClick={onClear}
              className="flex items-center gap-1 text-[10px] text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-red)] transition-colors ml-2"
              title="Clear history (Ctrl+L)"
            >
              <Trash2 className="w-3 h-3" />
            </button>
          )}
        </div>
      )}

      {/* Search overlay */}
      {searchOpen && (
        <TerminalSearch
          texts={outputTexts}
          onNavigate={handleSearchNavigate}
          onClose={handleSearchClose}
        />
      )}

      {/* Output area — virtualized */}
      <div
        ref={outputRef}
        className={`flex-1 ${wordWrap ? 'overflow-y-auto' : 'overflow-auto'} p-3 bg-[var(--arc-bg-deep)] min-h-0`}
        style={{ fontFamily: MONO_FONT, fontSize: 'var(--arc-code-font-size, 0.75rem)' }}
      >
        {isLoading && output.length === 0 && (
          <div className="flex items-center gap-2 text-[var(--arc-text-muted)] py-8 justify-center">
            <Loader2 className="w-3.5 h-3.5 animate-spin" />
            <span>Loading session...</span>
          </div>
        )}
        {!isLoading && output.length === 0 && (
          <div className="text-[var(--arc-text-muted)] text-center py-8">
            {emptyMessage}
          </div>
        )}
        {hasOutput && (
          <div style={{ height: `${virtualizer.getTotalSize()}px`, width: '100%', position: 'relative' }}>
            {virtualizer.getVirtualItems().map((virtualRow) => {
              const line = output[virtualRow.index];
              const blockIdx = lineBlockMap.get(virtualRow.index);
              const isBlockStart = blockIdx !== undefined && blocks[blockIdx]?.startIndex === virtualRow.index;

              return (
                <div
                  key={virtualRow.key}
                  ref={virtualizer.measureElement}
                  data-index={virtualRow.index}
                  className="group/line"
                  style={{
                    position: 'absolute',
                    top: 0,
                    left: 0,
                    width: '100%',
                    transform: `translateY(${virtualRow.start}px)`,
                  }}
                >
                  <div className="flex items-start">
                    {showLineNumbers && (
                      <span className="select-none text-[var(--arc-text-muted)] text-[9px] w-8 text-right pr-2 shrink-0 opacity-40 tabular-nums">
                        {virtualRow.index + 1}
                      </span>
                    )}
                    <div className="flex-1 min-w-0">
                      {renderLine(line)}
                    </div>
                    {/* Copy buttons on block start, visible on hover */}
                    {isBlockStart && (
                      <div className="flex gap-0.5 shrink-0 ml-1 opacity-0 group-hover/line:opacity-100 focus-within:opacity-100">
                        <button
                          onClick={() => copyCommand(blockIdx)}
                          className="p-0.5 rounded-sm text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)] transition-colors"
                          title="Copy command"
                        >
                          <Terminal className="w-3 h-3" />
                        </button>
                        <button
                          onClick={() => copyBlock(blockIdx)}
                          className="p-0.5 rounded-sm text-[var(--arc-text-muted)] hover:text-[var(--arc-accent-cyan)] transition-colors"
                          title="Copy output"
                        >
                          <Copy className="w-3 h-3" />
                        </button>
                      </div>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
        {running && (
          <div className="flex items-center gap-1.5 text-[var(--arc-text-muted)] mt-1">
            <Loader2 className="w-3 h-3 animate-spin" />
            <span>Running...</span>
          </div>
        )}
      </div>
    </>
  );
}
