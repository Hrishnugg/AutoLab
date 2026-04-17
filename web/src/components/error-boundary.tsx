import { Component, type ErrorInfo, type ReactNode } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { formatApiError } from '@/lib/format';
import { reportClientError } from '@/lib/telemetry';

interface Props {
  children: ReactNode;
  fallback?: (error: Error, reset: () => void) => ReactNode;
  onError?: (error: Error, info: ErrorInfo) => void;
}

interface State {
  error: Error | null;
}

class ErrorBoundaryImpl extends Component<
  Props & { onReset: () => void },
  State
> {
  state: State = { error: null };

  static getDerivedStateFromError(error: Error): State {
    return { error };
  }

  componentDidCatch(error: Error, info: ErrorInfo): void {
    if (import.meta.env.DEV) {
      console.error('[ErrorBoundary] caught', error, info.componentStack);
    }
    this.props.onError?.(error, info);
  }

  reset = (): void => {
    this.props.onReset();
    this.setState({ error: null });
  };

  render(): ReactNode {
    if (this.state.error) {
      if (this.props.fallback) {
        return this.props.fallback(this.state.error, this.reset);
      }
      return <DefaultErrorFallback error={this.state.error} onReset={this.reset} />;
    }
    return this.props.children;
  }
}

export function ErrorBoundary({ children, fallback, onError }: Props) {
  const queryClient = useQueryClient();
  const handleError = (error: Error, info: ErrorInfo) => {
    reportClientError(error, { componentStack: info.componentStack ?? undefined });
    onError?.(error, info);
  };
  return (
    <ErrorBoundaryImpl
      onReset={() => queryClient.invalidateQueries()}
      fallback={fallback}
      onError={handleError}
    >
      {children}
    </ErrorBoundaryImpl>
  );
}

function DefaultErrorFallback({ error, onReset }: { error: Error; onReset: () => void }) {
  return (
    <div className="mx-auto my-16 max-w-[640px]">
      <div className="glass-panel px-8 py-10">
        <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
          Something went wrong
        </p>
        <h2 className="font-editorial text-[28px] font-light leading-tight text-text-primary mb-3">
          This screen hit an unexpected error.
        </h2>
        <p className="font-body text-sm text-text-secondary mb-6">
          {formatApiError(error, 'An unknown error occurred while rendering this page.')}
        </p>
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={onReset}
            className="glass-pill px-5 py-2 font-body text-sm font-medium text-text-primary hover:bg-white/70 transition-colors"
          >
            Retry
          </button>
          <button
            type="button"
            onClick={() => window.location.reload()}
            className="font-body text-sm text-text-secondary hover:text-text-primary transition-colors"
          >
            Reload page
          </button>
        </div>
      </div>
    </div>
  );
}
