import { Outlet } from '@tanstack/react-router';
import { NavBar } from './nav-bar';

export function RootLayout() {
  return (
    <div className="min-h-screen bg-sage font-body text-text-primary">
      <div className="mx-auto max-w-[1440px] px-[60px] pt-3">
        <NavBar />
        <main>
          <Outlet />
        </main>
      </div>
    </div>
  );
}
