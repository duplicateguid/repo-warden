/**
 * How long a test waits for a skin presenter to draw for the first time.
 *
 * Presenters are `React.lazy` modules, so the first render of each one in a
 * test file imports and transforms the module and everything it pulls in.
 * On a loaded machine that takes far longer than the one second Testing
 * Library waits by default, and the wait then fails although nothing is wrong.
 * These only bound how long a test waits; what it waits for is unchanged.
 */
export const LAZY_LOAD_WAIT = { timeout: 20_000 } as const;

/** The time limit of a test that waits for a presenter's first render. */
export const LAZY_LOAD_TEST_MS = 30_000;
