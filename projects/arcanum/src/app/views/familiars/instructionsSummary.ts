import type { InstructionsReport } from '../../api/client';

/** Whether the report says that no tool has a user directory here. */
export const noToolHome = (report: InstructionsReport | null): boolean =>
  report !== null && !report.homes.claude.found && !report.homes.copilot.found;
