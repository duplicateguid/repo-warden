import type { InstructionFile, InstructionTool, InstructionsReport } from '../../api/client';

/**
 * Whether a session of the tool starts with the user's file. The report does not
 * say, so this follows the loading it names: always, or imported.
 */
const startsSession = (file: InstructionFile, tool: InstructionTool) =>
  file.repoId === '' && file.tools.includes(tool) && (file.loads === 'always' || file.loads === 'import');

/** About how many tokens of the user's own files start a session, a file reached by two names counted once. */
export function startTokens(files: ReadonlyArray<InstructionFile>, tool: InstructionTool): number {
  const counted = new Map<string, number>();
  for (const file of files) {
    if (startsSession(file, tool)) counted.set(file.linkTarget || `${file.dir}/${file.name}`, file.tokens);
  }
  return [...counted.values()].reduce((sum, tokens) => sum + tokens, 0);
}

/** The tool the headline is about: Claude, unless only Copilot is set up. */
export const headlineTool = ({ homes }: InstructionsReport): InstructionTool =>
  !homes.claude.found && homes.copilot.found ? 'copilot' : 'claude';

/** Whether the report says that no tool has a user directory here. */
export const noToolHome = (report: InstructionsReport | null): boolean =>
  report !== null && !report.homes.claude.found && !report.homes.copilot.found;
