import { Link, useRouterState } from '@tanstack/react-router';
import { useState, useRef, useEffect } from 'react';
import { LiveBadge } from '@/components/ui/live-badge';

interface NavLinkItem {
  to: string;
  label: string;
}

interface NavGroup {
  label: string;
  links: NavLinkItem[];
}

interface RouteContext {
  prefix: string;
  label: string;
  activeTo?: string;
}

const NAV_GROUPS: NavGroup[] = [
  {
    label: 'Operations',
    links: [
      { to: '/dashboard', label: 'Pipeline' },
      { to: '/jobs', label: 'Jobs' },
      { to: '/experiments', label: 'Experiments' },
      { to: '/engineer-sessions', label: 'Engineer Sessions' },
      { to: '/llm', label: 'LLM Observability' },
      { to: '/artifacts', label: 'Artifacts' },
      { to: '/audit', label: 'Audit Trail' },
    ],
  },
  {
    label: 'Research',
    links: [
      { to: '/research', label: 'Research Feed' },
      { to: '/discovery', label: 'Discovery' },
      { to: '/entities', label: 'Entities Hub' },
      { to: '/memory', label: 'Memory Search' },
    ],
  },
  {
    label: 'Governance',
    links: [
      { to: '/council', label: 'Strategic Council' },
      { to: '/manifests', label: 'Manifests' },
      { to: '/taste', label: 'Taste Analytics' },
      { to: '/taste/deep-dive', label: 'Taste Deep Dive' },
    ],
  },
];

const ROUTE_CONTEXTS: RouteContext[] = [
  { prefix: '/taste/deep-dive', label: 'Taste Deep Dive', activeTo: '/taste/deep-dive' },
  { prefix: '/jobs', label: 'Jobs', activeTo: '/jobs' },
  { prefix: '/artifacts', label: 'Artifacts', activeTo: '/artifacts' },
  { prefix: '/audit', label: 'Audit Trail', activeTo: '/audit' },
  { prefix: '/research', label: 'Research Feed', activeTo: '/research' },
  { prefix: '/discovery', label: 'Discovery', activeTo: '/discovery' },
  { prefix: '/engineer-sessions', label: 'Engineer Sessions', activeTo: '/engineer-sessions' },
  { prefix: '/experiments', label: 'Experiments', activeTo: '/experiments' },
  { prefix: '/llm', label: 'LLM Observability', activeTo: '/llm' },
  { prefix: '/memory', label: 'Memory Search', activeTo: '/memory' },
  { prefix: '/manifests', label: 'Manifests', activeTo: '/manifests' },
  { prefix: '/manifest', label: 'Manifests', activeTo: '/manifests' },
  { prefix: '/council', label: 'Strategic Council', activeTo: '/council' },
  { prefix: '/entities', label: 'Entities Hub', activeTo: '/entities' },
  { prefix: '/taste', label: 'Taste Analytics', activeTo: '/taste' },
  { prefix: '/proposals', label: 'Proposal Review' },
  { prefix: '/threads', label: 'Thread Overview', activeTo: '/entities' },
  { prefix: '/dashboard', label: 'Pipeline', activeTo: '/dashboard' },
];

function matchesRoute(currentPath: string, prefix: string): boolean {
  return currentPath === prefix || currentPath.startsWith(`${prefix}/`);
}

export function NavBar() {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  const router = useRouterState();
  const currentPath = router.location.pathname;

  // Close on outside click
  useEffect(() => {
    if (!open) return;
    function handleClick(e: MouseEvent) {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener('mousedown', handleClick);
    return () => document.removeEventListener('mousedown', handleClick);
  }, [open]);

  const currentRoute =
    ROUTE_CONTEXTS.find((route) => matchesRoute(currentPath, route.prefix)) ??
    { prefix: '/dashboard', label: 'Pipeline', activeTo: '/dashboard' };
  const activeTo = currentRoute.activeTo;

  return (
    <nav className="relative flex items-center justify-between py-4">
      <div className="relative" ref={ref}>
        <button
          onClick={() => setOpen(!open)}
          aria-label="Open navigation"
          className="flex cursor-pointer items-center gap-2 rounded-full border border-white/60 bg-white/50 px-[18px] py-2 font-body text-xs font-medium tracking-[0.04em] text-text-primary transition-colors hover:bg-white/70"
        >
          AUTOLAB <span className="text-text-muted">||</span>
        </button>

        {open && (
          <div className="absolute top-full left-0 z-50 mt-2 w-[280px] rounded-2xl border border-white/60 bg-white/72 p-3 shadow-lg backdrop-blur-xl">
            {NAV_GROUPS.map((group) => (
              <div key={group.label} className="mb-2 last:mb-0">
                <p className="font-body text-[10px] font-medium uppercase tracking-[0.06em] text-text-muted px-2 py-1.5">
                  {group.label}
                </p>
                {group.links.map((link) => (
                  <Link
                    key={link.to}
                    to={link.to}
                    onClick={() => setOpen(false)}
                    className={`block px-3 py-2 rounded-lg font-body text-sm transition-colors ${
                      activeTo === link.to
                        ? 'text-text-primary bg-white/50 font-medium'
                        : 'text-text-secondary hover:text-text-primary hover:bg-white/30'
                    }`}
                  >
                    {link.label}
                  </Link>
                ))}
              </div>
            ))}
          </div>
        )}
      </div>

      <div className="pointer-events-none absolute left-1/2 -translate-x-1/2">
        <div className="rounded-full border border-white/60 bg-white/50 px-5 py-2 font-body text-[10px] font-medium tracking-[0.08em] text-text-muted backdrop-blur-xl">
          V 1.0 2483-2121-XR
        </div>
      </div>

      <div className="flex items-center gap-3">
        <LiveBadge />
      </div>
    </nav>
  );
}
