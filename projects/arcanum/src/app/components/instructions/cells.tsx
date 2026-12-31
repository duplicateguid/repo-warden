/** The pieces the Instructions tables and the details pane draw alike. */
import type { InstructionFinding, InstructionTool } from '../../api/client';
import { kindCounts, TOOL_LABELS } from './instructionRows';
import { KindGlyph } from './KindGlyph';
import { KIND_META } from './kindMeta';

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

/** Each kind of finding once, one to a line. */
export function FindingKinds({ findings }: Readonly<{ findings: ReadonlyArray<InstructionFinding> }>) {
  return (
    <span className="flex w-[7rem] flex-col gap-0.5">
      {kindCounts(findings).map(({ kind, count }) => (
        <KindName key={kind} kind={kind} count={count} />
      ))}
    </span>
  );
}

export function ToolBadges({ tools }: Readonly<{ tools: ReadonlyArray<InstructionTool> }>) {
  return (
    <span className="flex flex-wrap gap-1">
      {tools.map((tool) => (
        <span key={tool} className="rounded border border-[var(--arc-border)] px-1 text-[11px] leading-4 text-[var(--arc-text-primary)]">
          {TOOL_LABELS[tool]}
        </span>
      ))}
    </span>
  );
}

/** A file's name, which opens it. */
export function FileName({ name, id, onOpenFile }: Readonly<{ name: string; id: string; onOpenFile: (id: string) => void }>) {
  return (
    <button
      type="button"
      data-file={id}
      onClick={() => onOpenFile(id)}
      className="max-w-full truncate text-left font-semibold text-[var(--arc-text-primary)] underline-offset-2 hover:underline"
    >
      {name}
    </button>
  );
}
