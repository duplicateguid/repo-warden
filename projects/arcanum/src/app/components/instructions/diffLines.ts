/** Reads the server's unified diff of one file. */
export type DiffLineKind = 'context' | 'added' | 'removed' | 'hunk' | 'note';

export interface DiffLine {
  kind: DiffLineKind;
  /** The line without its mark. */
  text: string;
}

const HUNK = '@@';
const KINDS: Record<string, DiffLineKind> = { ' ': 'context', '+': 'added', '-': 'removed', '\\': 'note' };

/**
 * The lines from the first hunk on: the headers before it name the file, which
 * the dialog already does. Inside a hunk every line has its mark, so a removed
 * line that starts with `--` is not taken for a header.
 */
export function diffLines(diff: string): DiffLine[] {
  const lines = diff.split('\n');
  if (lines.at(-1) === '') lines.pop();
  const first = lines.findIndex((line) => line.startsWith(HUNK));
  if (first < 0) return [];
  return lines.slice(first).map((line) => {
    if (line.startsWith(HUNK)) return { kind: 'hunk', text: line };
    const kind = KINDS[line[0]] ?? 'context';
    return { kind, text: kind === 'note' ? line.slice(2) : line.slice(1) };
  });
}

/** How many lines the diff adds and removes. */
export function diffCounts(lines: ReadonlyArray<DiffLine>): { added: number; removed: number } {
  const count = (kind: DiffLineKind) => lines.filter((line) => line.kind === kind).length;
  return { added: count('added'), removed: count('removed') };
}
