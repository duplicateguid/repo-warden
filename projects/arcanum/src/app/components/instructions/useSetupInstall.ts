import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type InstructionSetupInstall, type InstructionSetupPreview } from '../../api/client';
import { useVisibleInterval } from '../../hooks/useVisibleInterval';
import { errorMessage } from '../../lib/errorMessage';

export const STATUS_POLL_MS = 1000;

/**
 * Where an install of a part has got, as the dialog shows it. `checking` asks
 * whether one runs already, as after a reload of the page.
 */
export type SetupPhase =
  | { name: 'checking' }
  | { name: 'command' }
  | { name: 'previewing' }
  | { name: 'preview'; preview: InstructionSetupPreview }
  | { name: 'starting'; preview: InstructionSetupPreview }
  | { name: 'install'; install: InstructionSetupInstall };

export interface SetupInstallFlow {
  phase: SetupPhase;
  /** Why the last request failed; empty when it did not. */
  error: string;
  /** True while an install is being started or runs. */
  running: boolean;
  preview: () => void;
  install: () => void;
  cancel: () => void;
}

/**
 * Previews, starts, follows and cancels the install of the part with the id.
 * `onEnded` is called once, when an install that was followed has ended.
 */
export function useSetupInstall(id: string, onEnded: () => void): SetupInstallFlow {
  const [phase, setPhase] = useState<SetupPhase>({ name: 'checking' });
  const [error, setError] = useState('');
  const ended = useRef(false);

  const follow = useCallback(
    (install: InstructionSetupInstall) => {
      setPhase({ name: 'install', install });
      setError('');
      if (install.state === 'running' || ended.current) return;
      ended.current = true;
      onEnded();
    },
    [onEnded],
  );
  const fail = useCallback((err: unknown) => setError(errorMessage(err, String(err))), []);

  useEffect(() => {
    let current = true;
    api
      .getInstructionSetupStatus(id)
      // Only a running one is of interest: an older outcome is in the row already.
      .then((install) => (install.state === 'running' ? install : null))
      .catch(() => null)
      .then((install) => {
        if (!current) return;
        setPhase(install ? { name: 'install', install } : { name: 'command' });
      });
    return () => {
      current = false;
    };
  }, [id]);

  const watching = phase.name === 'install' && phase.install.state === 'running';
  const poll = useCallback(() => void api.getInstructionSetupStatus(id).then(follow, fail), [id, follow, fail]);
  useVisibleInterval(poll, STATUS_POLL_MS, watching);

  const preview = useCallback(() => {
    setPhase({ name: 'previewing' });
    setError('');
    api.previewInstructionSetup(id).then(
      (next) => setPhase({ name: 'preview', preview: next }),
      (err: unknown) => {
        setPhase({ name: 'command' });
        fail(err);
      },
    );
  }, [id, fail]);

  const install = useCallback(() => {
    if (phase.name !== 'preview') return;
    setPhase({ name: 'starting', preview: phase.preview });
    setError('');
    ended.current = false;
    api.installInstructionSetup(id).then(follow, (err: unknown) => {
      // A preview works once, so another is needed.
      setPhase({ name: 'command' });
      fail(err);
    });
  }, [id, phase, follow, fail]);

  // The poll shows how it ended. A refusal means it had ended already.
  const cancel = useCallback(() => void api.cancelInstructionSetup(id).catch(fail), [id, fail]);

  return { phase, error, running: watching || phase.name === 'starting', preview, install, cancel };
}
