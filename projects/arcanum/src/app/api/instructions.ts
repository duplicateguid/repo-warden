import { request } from './request';
import type { EditorResponse } from './types/editor';
import type { InstructionFileContent, InstructionSetupRow, InstructionsReport } from './types/instructions';

const INSTRUCTIONS_PATH = '/instructions';
const filePath = (id: string) => `${INSTRUCTIONS_PATH}/files/${encodeURIComponent(id)}`;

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

  /** The content of a file of the last report, read now. */
  getInstructionFile(id: string): Promise<InstructionFileContent> {
    return request<InstructionFileContent>(filePath(id));
  },

  /** Open a file of the last report in the editor. */
  openInstructionFile(id: string): Promise<EditorResponse> {
    return request<EditorResponse>(`${filePath(id)}/open`, { method: 'POST' });
  },
};
