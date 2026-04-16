import { Outlet } from '@tanstack/react-router';
import { NavBar } from './nav-bar';
import { LiveUpdatesProvider } from '@/lib/live-updates';

export function RootLayout() {
  return (
    <LiveUpdatesProvider>
      <div className="min-h-screen bg-sage font-body text-text-primary">
        <div className="mx-auto max-w-[1440px] px-[60px] pt-3">
          <NavBar />
          <main>
            <Outlet />
          </main>
        </div>
      </div>
    </LiveUpdatesProvider>
  );
}
