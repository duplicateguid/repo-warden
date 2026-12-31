import { request } from './request';
import type { EditorResponse } from './types/editor';
import type {
  InstructionFileContent,
  InstructionSetupInstall,
  InstructionSetupPreview,
  InstructionSetupRow,
  InstructionsReport,
} from './types/instructions';

const INSTRUCTIONS_PATH = '/instructions';
const filePath = (id: string) => `${INSTRUCTIONS_PATH}/files/${encodeURIComponent(id)}`;
const setupPath = (id: string, action: string) => `${INSTRUCTIONS_PATH}/setup/${encodeURIComponent(id)}/${action}`;

export const instructionsApi = {
  /** The last report of the instruction files the server has built. */
  getInstructions(): Promise<InstructionsReport> {
    return request<InstructionsReport>(INSTRUCTIONS_PATH);
  },

  /** Which of the tools that work on instruction files are in place. */
  getInstructionsSetup(): Promise<InstructionSetupRow[]> {
    return request<InstructionSetupRow[]>(`${INSTRUCTIONS_PATH}/setup`);
  },

  /** What an install of a part of the setup would do. Running it may dry-run a script. */
  previewInstructionSetup(id: string): Promise<InstructionSetupPreview> {
    return request<InstructionSetupPreview>(setupPath(id, 'preview'), { method: 'POST' });
  },

  /** Start the install that the last preview showed. It does not wait for it. */
  installInstructionSetup(id: string): Promise<InstructionSetupInstall> {
    return request<InstructionSetupInstall>(setupPath(id, 'install'), { method: 'POST' });
  },

  /** The last install of a part of the setup. */
  getInstructionSetupStatus(id: string): Promise<InstructionSetupInstall> {
    return request<InstructionSetupInstall>(setupPath(id, 'status'));
  },

  /** Stop the running install of a part of the setup. */
  cancelInstructionSetup(id: string): Promise<InstructionSetupInstall> {
    return request<InstructionSetupInstall>(setupPath(id, 'install'), { method: 'DELETE' });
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
