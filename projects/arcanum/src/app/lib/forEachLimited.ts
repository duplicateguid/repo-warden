/**
 * Runs `task` on every item, at most `limit` at a time, and resolves once all
 * have ended. A task that fails does not stop the others.
 */
export async function forEachLimited<T>(items: readonly T[], limit: number, task: (item: T) => Promise<void>): Promise<void> {
  const queue = items.values();
  const worker = async () => {
    for (const item of queue) {
      try {
        await task(item);
      } catch {
        // Reporting a failure is the task's own business.
      }
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
}
