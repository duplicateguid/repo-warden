const REDUCED_MOTION_QUERY = '(prefers-reduced-motion: reduce)';
const VISIBILITY_EVENT = 'visibilitychange';
const MEDIA_CHANGE_EVENT = 'change';

/**
 * Drive `onFrame` from requestAnimationFrame only while the page is visible and
 * the user has not asked for reduced motion.
 *
 * A hidden tab otherwise keeps a full canvas redraw going for nobody. The loop
 * is cancelled on `visibilitychange` and resumed when the page is shown again;
 * a live change to `prefers-reduced-motion` stops or restarts it the same way.
 * Returns a disposer that cancels the pending frame and removes both listeners.
 */
export function runWhileActive(onFrame: (time: number) => void): () => void {
  const doc = globalThis.document;
  const reducedMotion = globalThis.matchMedia?.(REDUCED_MOTION_QUERY);
  let raf = 0;
  let running = false;

  const frame = (time: number) => {
    onFrame(time);
    if (running) raf = requestAnimationFrame(frame);
  };

  const stop = () => {
    if (!running) return;
    running = false;
    cancelAnimationFrame(raf);
  };

  const start = () => {
    if (running) return;
    running = true;
    raf = requestAnimationFrame(frame);
  };

  const sync = () => {
    const shouldRun = !doc?.hidden && !reducedMotion?.matches;
    if (shouldRun) start();
    else stop();
  };

  doc?.addEventListener(VISIBILITY_EVENT, sync);
  reducedMotion?.addEventListener?.(MEDIA_CHANGE_EVENT, sync);
  sync();

  return () => {
    stop();
    doc?.removeEventListener(VISIBILITY_EVENT, sync);
    reducedMotion?.removeEventListener?.(MEDIA_CHANGE_EVENT, sync);
  };
}
