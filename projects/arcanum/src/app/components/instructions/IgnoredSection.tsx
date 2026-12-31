/**
 * The heading of the files that only the tool Arcanum is not set to use reads:
 * a button that shows and hides them, closed to begin with. The table and the
 * details pane list the files under it, each in its own way.
 */
import type { InstructionFile, InstructionTool } from '../../api/client';
import { aboutTokens, loadsLabel, otherTool, TOOL_LABELS } from './instructionRows';
import { NUMERALS } from './tableCells';

export const ignoredTitle = (tool: InstructionTool) => `Ignored by ${TOOL_LABELS[tool]}`;

/** `Copilot: always`: who reads an ignored file, and when. */
export const readerLoads = (file: InstructionFile, activeTool: InstructionTool) =>
  `${TOOL_LABELS[otherTool(activeTool)]}: ${loadsLabel(file).toLowerCase()}`;

export interface IgnoredToggleProps {
  /** The tool that ignores the files. */
  tool: InstructionTool;
  files: ReadonlyArray<InstructionFile>;
  open: boolean;
  onToggle: () => void;
}

export function IgnoredToggle({ tool, files, open, onToggle }: Readonly<IgnoredToggleProps>) {
  const tokens = files.reduce((sum, file) => sum + file.tokens, 0);
  return (
    <button
      type="button"
      aria-expanded={open}
      onClick={onToggle}
      className="flex w-full flex-wrap items-center gap-x-2 whitespace-normal py-1 text-left text-xs text-[var(--arc-text-secondary)]"
    >
      <span aria-hidden="true">{open ? '▾' : '▸'}</span>
      <span className="font-semibold text-[var(--arc-text-primary)]">{ignoredTitle(tool)}</span>
      <span className={NUMERALS}>
        {files.length} {files.length === 1 ? 'file' : 'files'} · {aboutTokens(tokens)} tokens
      </span>
      <span className="ml-auto text-[var(--arc-text-muted)]">
        Only {TOOL_LABELS[otherTool(tool)]} reads these. They cost a {TOOL_LABELS[tool]} session nothing.
      </span>
    </button>
  );
}
