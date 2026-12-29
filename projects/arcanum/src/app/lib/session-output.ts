import type { SessionEntry } from '../api/client';

export interface OutputLine {
  text: string;
  stream: string;
  timestamp?: string;
}

/** A group of output lines belonging to a single command execution. */
export interface OutputBlock {
  commandIndex: number;
  startIndex: number;
  endIndex: number;
  commandText: string;
}

export const MONO_FONT = "var(--arc-code-font, 'JetBrainsMono Nerd Font', 'FiraCode Nerd Font', 'Hack Nerd Font', 'JetBrains Mono', 'Fira Code', monospace)";

const COLLAPSE_THRESHOLD = 20;
const PREVIEW_LINES = 3;

// Module-level scroll position cache (survives component unmount, not page refresh)
export const scrollPositions = new Map<string, number>();

export function escapeHtml(s: string): string {
  return s.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;');
}

/** Format timestamp for display as HH:MM:SS */
export function formatTime(ts: string): string {
  return new Date(ts).toLocaleTimeString('en-US', { hour12: false });
}

export function formatSessionDate(ts: string): string {
  const d = new Date(ts);
  const today = new Date();
  const yesterday = new Date(today);
  yesterday.setDate(yesterday.getDate() - 1);

  if (d.toDateString() === today.toDateString()) return 'Today';
  if (d.toDateString() === yesterday.toDateString()) return 'Yesterday';
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: 'numeric' });
}

/** Format exit code + duration into an OutputLine */
export function formatExitLine(exitCode: number, duration: string): OutputLine {
  const text = exitCode === 0 ? `✓ Done (${duration})` : `✗ Exit ${exitCode} (${duration})`;
  const stream = exitCode === 0 ? 'success' : 'error';
  return { text, stream };
}

/** Auto-linkify URLs in HTML-escaped content. Only http/https protocols for XSS safety. */
export function linkifyHtml(html: string): string {
  return html.replaceAll(
    /(https?:\/\/[^\s<>&"')\]]+)/g,
    '<a href="$1" target="_blank" rel="noopener noreferrer" class="text-[var(--arc-accent-blue)] hover:underline cursor-pointer">$1</a>',
  );
}

/** Group output lines into command blocks for copy functionality. */
export function groupOutputBlocks(output: OutputLine[]): OutputBlock[] {
  const blocks: OutputBlock[] = [];
  let current: OutputBlock | null = null;

  for (let i = 0; i < output.length; i++) {
    const line = output[i];
    if (line.stream === 'command' || line.stream === 'trimmed') {
      if (current) {
        current.endIndex = i - 1;
        blocks.push(current);
      }
      current = {
        commandIndex: i,
        startIndex: i,
        endIndex: i,
        commandText: line.text,
      };
    } else if (line.stream === 'separator') {
      if (current) {
        current.endIndex = i - 1;
        blocks.push(current);
        current = null;
      }
    }
  }
  if (current) {
    current.endIndex = output.length - 1;
    blocks.push(current);
  }
  return blocks;
}

/**
 * The index of the block that holds an output line, or -1 when none does.
 * `blocks` is in output order, as groupOutputBlocks returns it, so this halves
 * its way there instead of needing a map of every line.
 */
export function findBlockIndex(blocks: readonly OutputBlock[], line: number): number {
  let low = 0;
  let high = blocks.length - 1;
  while (low <= high) {
    const middle = (low + high) >> 1;
    if (line < blocks[middle].startIndex) high = middle - 1;
    else if (line > blocks[middle].endIndex) low = middle + 1;
    else return middle;
  }
  return -1;
}

export function sourceBadge(source?: string): string {
  return source && source !== 'manual' ? `  [${source}]` : '';
}

export function dateSeparatorLine(date: string): OutputLine {
  return { text: `── ${date} ──`, stream: 'separator' };
}

export function trimmedEntryLine(entry: SessionEntry): OutputLine {
  const icon = entry.exit_code === 0 ? '✓' : '✗';
  return {
    text: `▸ ${entry.command} — ${icon} exit ${entry.exit_code}, ${entry.duration}${sourceBadge(entry.source)}`,
    stream: 'trimmed',
    timestamp: formatTime(entry.timestamp),
  };
}

export function commandEntryLine(entry: SessionEntry): OutputLine {
  return {
    text: `$ ${entry.command}${sourceBadge(entry.source)}`,
    stream: 'command',
    timestamp: formatTime(entry.timestamp),
  };
}

export function shouldCollapseOutput(outputLines: OutputLine[], isExpanded: boolean): boolean {
  return outputLines.length > COLLAPSE_THRESHOLD && !isExpanded;
}

export function collapsedOutputLines(outputLines: OutputLine[], entryId: string): OutputLine[] {
  const hidden = outputLines.length - PREVIEW_LINES * 2;
  return [
    ...copyOutputTextAndStream(outputLines.slice(0, PREVIEW_LINES)),
    { text: `▸ ${hidden} more lines — click to expand [${entryId}]`, stream: 'collapsed' },
    ...copyOutputTextAndStream(outputLines.slice(-PREVIEW_LINES)),
  ];
}

export function copyOutputTextAndStream(outputLines: OutputLine[]): OutputLine[] {
  return outputLines.map(ol => ({ text: ol.text, stream: ol.stream }));
}

export function visibleEntryOutputLines(entry: SessionEntry, isExpanded: boolean): OutputLine[] {
  if (shouldCollapseOutput(entry.output, isExpanded)) {
    return collapsedOutputLines(entry.output, entry.id);
  }

  return copyOutputTextAndStream(entry.output);
}

export function sessionEntryToOutputLines(entry: SessionEntry, isExpanded: boolean): OutputLine[] {
  if (entry.trimmed) {
    return [trimmedEntryLine(entry)];
  }

  return [
    commandEntryLine(entry),
    ...visibleEntryOutputLines(entry, isExpanded),
    formatExitLine(entry.exit_code, entry.duration),
  ];
}

/** Convert persisted session entries to OutputLine[] with date separators and collapsible output */
export function sessionEntriesToOutput(entries: SessionEntry[], expandedEntries: Set<string>): OutputLine[] {
  const lines: OutputLine[] = [];
  let lastDate = '';

  for (const entry of entries) {
    const date = formatSessionDate(entry.timestamp);
    if (date !== lastDate) {
      lines.push(dateSeparatorLine(date));
      lastDate = date;
    }

    lines.push(...sessionEntryToOutputLines(entry, expandedEntries.has(entry.id)));
  }
  return lines;
}

/** Map stream type to Tailwind color classes */
export function lineColor(stream: string): string {
  switch (stream) {
    case 'command': return 'text-[var(--arc-accent-cyan)]';
    case 'stderr': return 'text-[var(--arc-accent-red)] border-l-2 border-[var(--arc-accent-red)]/40 pl-2';
    case 'error': return 'text-[var(--arc-accent-red)]';
    case 'success': return 'text-[var(--arc-accent-green)]';
    case 'separator': return 'text-[var(--arc-text-muted)]';
    case 'trimmed': return 'text-[var(--arc-text-muted)] italic';
    case 'collapsed': return 'text-[var(--arc-accent-blue)] cursor-pointer hover:text-[var(--arc-text-primary)]';
    default: return 'text-[var(--arc-text-secondary)]';
  }
}
