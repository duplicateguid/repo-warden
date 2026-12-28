import { Component, type ErrorInfo, type ReactNode } from 'react';
import { AlertCircle } from 'lucide-react';

// Error boundary to keep a tab crash from taking down repository details.
interface TabErrorBoundaryProps { tabName: string; children: ReactNode }
interface TabErrorBoundaryState { hasError: boolean; error: Error | null }

export class TabErrorBoundary extends Component<TabErrorBoundaryProps, TabErrorBoundaryState> {
  state: TabErrorBoundaryState = { hasError: false, error: null };

  static getDerivedStateFromError(error: Error) {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error(`[${this.props.tabName}] Render error:`, error, info.componentStack);
  }

  render() {
    if (this.state.hasError) {
      return (
        <div className="flex-1 flex flex-col items-center justify-center gap-3 p-6 text-center">
          <AlertCircle className="w-8 h-8 text-[var(--arc-accent-red)]" />
          <div className="text-[11px] text-[var(--arc-accent-red)] font-medium">
            {this.props.tabName} tab crashed
          </div>
          <div className="text-[10px] text-[var(--arc-text-muted)] max-w-xs">
            {this.state.error?.message || 'An unexpected error occurred'}
          </div>
          <button
            onClick={() => this.setState({ hasError: false, error: null })}
            className="px-3 py-1.5 rounded-sm text-[11px] font-medium bg-[var(--arc-bg-surface)] text-[var(--arc-text-secondary)] hover:bg-[var(--arc-bg-hover)] hover:text-[var(--arc-text-primary)] transition-all border border-[var(--arc-bg-hover)]"
          >
            Try Again
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}
