import type { InstructionTool, InstructionsReport } from '../../api/client';

/** The tool the headline is about: Claude, unless only Copilot is set up. */
export const headlineTool = ({ homes }: InstructionsReport): InstructionTool =>
  !homes.claude.found && homes.copilot.found ? 'copilot' : 'claude';

/** Whether the report says that no tool has a user directory here. */
export const noToolHome = (report: InstructionsReport | null): boolean =>
  report !== null && !report.homes.claude.found && !report.homes.copilot.found;
