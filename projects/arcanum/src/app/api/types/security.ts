/** Handlers driven by the security-fix status SSE stream. */
export interface FixStatusHandlers {
  onStep?: (data: { step: number; status: string; message: string }) => void;
  onOutput?: (line: string) => void;
  onDone?: (data: { status: string; prURL?: string; error?: string }) => void;
  /** The connection failed, or ended before `onDone`. The fix may still be running. */
  onError?: () => void;
  onHeartbeat?: () => void;
}
