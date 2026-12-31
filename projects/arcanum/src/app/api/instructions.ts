import { request } from './request';
import type { InstructionsReport } from './types/instructions';

const INSTRUCTIONS_PATH = '/instructions';

export const instructionsApi = {
  /** The last report of the instruction files the server has built. */
  getInstructions(): Promise<InstructionsReport> {
    return request<InstructionsReport>(INSTRUCTIONS_PATH);
  },

  /** Read the files again and return what is there. */
  refreshInstructions(): Promise<InstructionsReport> {
    return request<InstructionsReport>(`${INSTRUCTIONS_PATH}/refresh`, { method: 'POST' });
  },
};
