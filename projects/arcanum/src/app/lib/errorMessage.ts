const UNKNOWN_ERROR = 'Unknown error';

/** Fallback for a message that continues a sentence, such as a list of failures. */
export const UNKNOWN_ERROR_MID_SENTENCE = 'unknown error';

/** Fallback for a line that already starts with "Error:". */
export const UNKNOWN_CAUSE = 'Unknown';

/** The message of a thrown value, or `fallback` when it is not an Error. */
export function errorMessage(err: unknown, fallback: string = UNKNOWN_ERROR): string {
  return err instanceof Error ? err.message : fallback;
}
