import { useCallback, useEffect, useRef, useState } from 'react';
import { api, type InstructionFileContent } from '../../api/client';
import { errorMessage } from '../../lib/errorMessage';

export interface FileContentState {
  data: InstructionFileContent | null;
  /** Why the last read failed; there is no content then. */
  error: string;
  /** Reads again. What was read before stays until the answer. */
  reload: () => void;
}

/** The content of one instruction file, read when it is first shown. */
export function useFileContent(id: string): FileContentState {
  const [state, setState] = useState<Pick<FileContentState, 'data' | 'error'>>({ data: null, error: '' });
  // Only the answer to the latest read counts.
  const latest = useRef(0);

  const reload = useCallback(() => {
    const read = ++latest.current;
    api.getInstructionFile(id).then(
      (data) => read === latest.current && setState({ data, error: '' }),
      (err: unknown) => read === latest.current && setState({ data: null, error: errorMessage(err) }),
    );
  }, [id]);

  useEffect(() => reload(), [reload]);

  return { ...state, reload };
}
