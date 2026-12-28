/** Handlers driven by the security-fix status SSE stream. */
export interface FixStatusHandlers {
  onStep?: (data: { step: number; status: string; message: string }) => void;
  onOutput?: (line: string) => void;
  onDone?: (data: { status: string; prURL?: string; error?: string }) => void;
  onError?: () => void;
  onHeartbeat?: () => void;
}
