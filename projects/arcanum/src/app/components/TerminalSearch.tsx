import { useState, useEffect, useRef, useCallback } from 'react';
import { Search, X, ChevronUp, ChevronDown, CaseSensitive } from 'lucide-react';

interface TerminalSearchProps {
  /** Total output lines to search through */
  texts: string[];
  /** Called when the active match changes — scrolls to that line index */
  onNavigate: (lineIndex: number) => void;
  onClose: () => void;
}

export function TerminalSearch({ texts, onNavigate, onClose }: Readonly<TerminalSearchProps>) {
  const [query, setQuery] = useState('');
  const [caseSensitive, setCaseSensitive] = useState(false);
  const [matchIndices, setMatchIndices] = useState<number[]>([]);
  const [activeMatch, setActiveMatch] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  // Find matches whenever query or texts change
  useEffect(() => {
    if (!query) {
      setMatchIndices([]);
      setActiveMatch(0);
      return;
    }

    const q = caseSensitive ? query : query.toLowerCase();
    const indices: number[] = [];
    for (let i = 0; i < texts.length; i++) {
      const text = caseSensitive ? texts[i] : texts[i].toLowerCase();
      if (text.includes(q)) {
        indices.push(i);
      }
    }
    setMatchIndices(indices);
    setActiveMatch(0);
    if (indices.length > 0) {
      onNavigate(indices[0]);
    }
  }, [query, texts, caseSensitive, onNavigate]);

  const goNext = useCallback(() => {
    if (matchIndices.length === 0) return;
    const next = (activeMatch + 1) % matchIndices.length;
    setActiveMatch(next);
    onNavigate(matchIndices[next]);
  }, [activeMatch, matchIndices, onNavigate]);

  const goPrev = useCallback(() => {
    if (matchIndices.length === 0) return;
    const prev = (activeMatch - 1 + matchIndices.length) % matchIndices.length;
    setActiveMatch(prev);
    onNavigate(matchIndices[prev]);
  }, [activeMatch, matchIndices, onNavigate]);

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      onClose();
    } else if (e.key === 'Enter' && e.shiftKey) {
      goPrev();
    } else if (e.key === 'Enter') {
      goNext();
    }
  };

  return (
    <div className="flex items-center gap-1.5 px-3 py-1.5 bg-[var(--arc-bg-surface)] border-b border-[var(--arc-border)]">
      <Search className="w-3.5 h-3.5 text-[var(--arc-text-muted)] shrink-0" />
      <input
        ref={inputRef}
        type="text"
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={handleKeyDown}
        placeholder="Search output..."
        className="flex-1 bg-transparent text-xs text-[var(--arc-text-primary)] outline-none placeholder:text-[var(--arc-text-muted)]"
      />
      {query && (
        <span className="text-[9px] text-[var(--arc-text-muted)] shrink-0 tabular-nums">
          {matchIndices.length > 0 ? `${activeMatch + 1}/${matchIndices.length}` : 'No matches'}
        </span>
      )}
      <button
        onClick={() => setCaseSensitive(!caseSensitive)}
        className={`p-0.5 rounded-sm transition-colors ${caseSensitive ? 'text-[var(--arc-accent-cyan)] bg-[var(--arc-bg-hover)]' : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)]'}`}
        title="Case sensitive"
      >
        <CaseSensitive className="w-3.5 h-3.5" />
      </button>
      <button onClick={goPrev} className="text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] p-0.5" title="Previous match (Shift+Enter)">
        <ChevronUp className="w-3.5 h-3.5" />
      </button>
      <button onClick={goNext} className="text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] p-0.5" title="Next match (Enter)">
        <ChevronDown className="w-3.5 h-3.5" />
      </button>
      <button onClick={onClose} className="text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)] p-0.5" title="Close (Escape)">
        <X className="w-3.5 h-3.5" />
      </button>
    </div>
  );
}

/** Highlight search matches within HTML text. Returns HTML with <mark> tags. */
let cachedHighlightRegex: { key: string; regex: RegExp } | null = null;

function getHighlightRegex(query: string, caseSensitive: boolean): RegExp {
  const escaped = query.replaceAll(/[.*+?^${}()|[\]\\]/g, String.raw`\$&`);
  const flags = caseSensitive ? 'g' : 'gi';
  const key = `${flags}:${escaped}`;
  if (cachedHighlightRegex?.key === key) {
    cachedHighlightRegex.regex.lastIndex = 0;
    return cachedHighlightRegex.regex;
  }
  const regex = new RegExp(`(${escaped})`, flags);
  cachedHighlightRegex = { key, regex };
  return regex;
}

export function highlightMatches(html: string, query: string, caseSensitive: boolean): string {
  if (!query) return html;
  const regex = getHighlightRegex(query, caseSensitive);
  // Only replace in text nodes (outside of HTML tags)
  return html.replaceAll(/>([^<]{1,100000})</g, (_match, text: string) => {
    const highlighted = text.replace(regex, '<mark class="bg-[var(--arc-accent-gold)]/30 text-inherit rounded-sm">$1</mark>');
    return `>${highlighted}<`;
  });
}
