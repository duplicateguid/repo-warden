import { request } from './request';
import type { InstructionSetupRow, InstructionsReport } from './types/instructions';

const INSTRUCTIONS_PATH = '/instructions';

export const instructionsApi = {
  /** The last report of the instruction files the server has built. */
  getInstructions(): Promise<InstructionsReport> {
    return request<InstructionsReport>(INSTRUCTIONS_PATH);
  },

  /** Which of the tools that work on instruction files are in place. */
  getInstructionsSetup(): Promise<InstructionSetupRow[]> {
    return request<InstructionSetupRow[]>(`${INSTRUCTIONS_PATH}/setup`);
  },

  /** Read the files again and return what is there. */
  refreshInstructions(): Promise<InstructionsReport> {
    return request<InstructionsReport>(`${INSTRUCTIONS_PATH}/refresh`, { method: 'POST' });
  },
};
