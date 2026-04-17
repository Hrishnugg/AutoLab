import { Outlet, useRouterState } from '@tanstack/react-router';
import { NavBar } from './nav-bar';
import { LiveUpdatesProvider } from '@/lib/live-updates';
import { ErrorBoundary } from '@/components/error-boundary';

export function RootLayout() {
  const routeKey = useRouterState({ select: (state) => state.location.pathname });
  return (
    <LiveUpdatesProvider>
      <div className="min-h-screen bg-sage font-body text-text-primary">
        <div className="mx-auto max-w-[1440px] px-[60px] pt-3">
          <NavBar />
          <main>
            <ErrorBoundary key={routeKey}>
              <Outlet />
            </ErrorBoundary>
          </main>
        </div>
      </div>
    </LiveUpdatesProvider>
  );
}
