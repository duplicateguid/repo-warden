import { api } from '../../api/client';

const STATUS_POLL_MS = 500;

/**
 * Starts a part of the setup that is installed and does not run, and waits for
 * it. It goes the way of an install, whose preview has nothing to show here.
 */
export async function startSetupPart(id: string): Promise<void> {
  await api.previewInstructionSetup(id);
  let start = await api.installInstructionSetup(id);
  while (start.state === 'running') {
    await new Promise((resolve) => setTimeout(resolve, STATUS_POLL_MS));
    start = await api.getInstructionSetupStatus(id);
  }
  if (start.state !== 'succeeded') throw new Error(start.error || start.state);
}
