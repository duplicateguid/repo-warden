/** The pieces the Instructions tables and the details pane draw alike. */
import { cn } from '@loom/utils';
import type { InstructionFinding, InstructionTool } from '../../api/client';
import { kindCounts, TOOL_LABELS } from './instructionRows';
import { KindGlyph } from './KindGlyph';
import { KIND_META } from './kindMeta';

const MUTED = 'text-[var(--arc-text-muted)]';

/** A kind's glyph beside its label, which is what assistive technology reads. */
export function KindName({ kind, count = 1 }: Readonly<{ kind: InstructionFinding['kind']; count?: number }>) {
  return (
    <span className="flex items-center gap-1.5 whitespace-nowrap">
      <span aria-hidden="true" className="flex">
        <KindGlyph kind={kind} />
      </span>
      {KIND_META[kind].label}
      {count > 1 && ` ×${count}`}
    </span>
  );
}

/** What a cell says when it has nothing to say. */
export function Nothing() {
  return <span className="text-[var(--arc-text-muted)]">–</span>;
}

/** The first kind of finding, and how many findings are of other kinds. */
export function FindingSummary({ findings }: Readonly<{ findings: ReadonlyArray<InstructionFinding> }>) {
  const [first, ...rest] = kindCounts(findings);
  if (!first) return <Nothing />;
  const more = rest.reduce((sum, { count }) => sum + count, 0);
  const others = rest.map(({ kind }) => KIND_META[kind].label).join(', ');
  return (
    <span className="flex flex-wrap items-center gap-x-1.5 text-[var(--arc-text-primary)]" title={others || undefined}>
      <KindName kind={first.kind} count={first.count} />
      {more > 0 && (
        <span className="text-[var(--arc-text-muted)]">
          +{more}
          <span className="sr-only">: {others}</span>
        </span>
      )}
    </span>
  );
}

const TOOL_MARKS: Record<InstructionTool, string> = { claude: 'C', copilot: 'Co' };

/** A short mark for each tool, named in full for assistive technology. */
export function ToolBadges({ tools, muted }: Readonly<{ tools: ReadonlyArray<InstructionTool>; muted?: boolean }>) {
  return (
    <span className="flex flex-wrap gap-1">
      {tools.map((tool) => (
        <span
          key={tool}
          role="img"
          aria-label={TOOL_LABELS[tool]}
          title={TOOL_LABELS[tool]}
          className={cn(
            'inline-flex h-[18px] min-w-[22px] items-center justify-center rounded border border-[var(--arc-border)] px-0.5 text-[10px] font-semibold text-[var(--arc-text-secondary)]',
            muted && MUTED,
          )}
        >
          {TOOL_MARKS[tool]}
        </span>
      ))}
    </span>
  );
}

/** A file's name, which opens it. It takes the size of the text around it. */
export function FileName({
  name,
  id,
  onOpenFile,
  muted,
}: Readonly<{ name: string; id: string; onOpenFile: (id: string) => void; muted?: boolean }>) {
  return (
    <button
      type="button"
      data-file={id}
      onClick={() => onOpenFile(id)}
      className={cn(
        'max-w-full truncate text-left font-medium [font-size:inherit] [line-height:inherit] text-[var(--arc-text-primary)] underline-offset-2 hover:underline',
        muted && MUTED,
      )}
    >
      {name}
    </button>
  );
}
