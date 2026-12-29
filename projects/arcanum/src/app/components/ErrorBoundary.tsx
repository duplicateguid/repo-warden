import { Component, type ErrorInfo, type ReactNode } from 'react';
import { AlertCircle } from 'lucide-react';
import { accentAction } from '../lib/controls';
import { errorMessage } from '../lib/errorMessage';
import { trackRenderError } from '../lib/usageTracking';

const NO_MESSAGE = 'An unexpected error occurred';

const RETRY_BUTTON =
  'px-3 py-1.5 rounded-sm text-[11px] font-medium bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] ' +
  'hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)] transition-all border border-[var(--arc-bg-hover)]';

const FALLBACK_BASE = 'flex flex-col items-center justify-center gap-3 p-6 text-center';

/**
 * What a boundary protects, which decides its fallback:
 *
 *   tab  - part of a view. "Try Again" renders it again and leaves the rest of
 *          the view, such as an open terminal, alone.
 *   view - a whole route. "Reload" loads the page again, which is also the only
 *          way out of a chunk that failed to load: React.lazy keeps the failure.
 *   app  - everything, so the fallback fills the window and paints its own
 *          background. It must not need any provider.
 */
export type ErrorBoundaryScope = 'tab' | 'view' | 'app';

const FALLBACK_LAYOUT: Record<ErrorBoundaryScope, string> = {
  tab: `flex-1 ${FALLBACK_BASE}`,
  view: `min-h-full ${FALLBACK_BASE}`,
  app: `min-h-screen bg-[var(--arc-bg-deep)] ${FALLBACK_BASE}`,
};

interface ErrorBoundaryProps {
  /** What crashed, as the subject of "... crashed". */
  name: string;
  scope: ErrorBoundaryScope;
  /**
   * A crashed boundary renders its children again when this changes. Healthy
   * children are not affected, unlike with a `key`, which would remount them.
   */
  resetKey?: string;
  children: ReactNode;
}

interface ErrorBoundaryState { hasError: boolean; error: unknown }

const HEALTHY: ErrorBoundaryState = { hasError: false, error: null };

function reloadPage(): void {
  globalThis.location.reload();
}

/** Keeps a render crash from taking down more than the part it wraps. */
export class ErrorBoundary extends Component<Readonly<ErrorBoundaryProps>, ErrorBoundaryState> {
  state: ErrorBoundaryState = HEALTHY;

  static getDerivedStateFromError(error: unknown): ErrorBoundaryState {
    return { hasError: true, error };
  }

  componentDidCatch(error: unknown, info: ErrorInfo) {
    console.error(`[${this.props.name}] Render error:`, error, info.componentStack);
    // A caught error never reaches the window's error event, so count it here.
    trackRenderError(error);
  }

  componentDidUpdate(prevProps: ErrorBoundaryProps, prevState: ErrorBoundaryState) {
    // Only a crash from before the change is cleared: children that crash in the
    // same update as the change would otherwise be rendered again at once.
    if (prevState.hasError && this.state.hasError && prevProps.resetKey !== this.props.resetKey) this.reset();
  }

  private readonly reset = () => this.setState(HEALTHY);

  render() {
    const { name, scope, children } = this.props;
    if (!this.state.hasError) return children;

    const isTab = scope === 'tab';
    return (
      <div role="alert" className={FALLBACK_LAYOUT[scope]}>
        <AlertCircle className="w-8 h-8 text-[var(--arc-accent-red)]" />
        <div className={`${isTab ? 'text-[11px]' : 'text-sm'} text-[var(--arc-accent-red)] font-medium`}>
          {name} crashed
        </div>
        <div className={`${isTab ? 'text-[10px]' : 'text-xs'} text-[var(--arc-text-muted)] max-w-xs break-words`}>
          {errorMessage(this.state.error, NO_MESSAGE) || NO_MESSAGE}
        </div>
        {isTab ? (
          <button type="button" onClick={this.reset} className={RETRY_BUTTON}>Try Again</button>
        ) : (
          <button type="button" onClick={reloadPage} className={accentAction('cyan', 'lg')}>Reload</button>
        )}
      </div>
    );
  }
}
