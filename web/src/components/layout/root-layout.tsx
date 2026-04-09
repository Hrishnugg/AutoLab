import { Outlet } from '@tanstack/react-router';
import { NavBar } from './nav-bar';

export function RootLayout() {
  return (
    <div className="min-h-screen bg-sage font-body text-text-primary">
      <div className="mx-auto max-w-[1312px] px-8">
        <NavBar />
        <main>
          <Outlet />
        </main>
      </div>
    </div>
  );
}
