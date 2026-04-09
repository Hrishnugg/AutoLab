import { Link, useRouterState } from '@tanstack/react-router';
import { useState, useRef, useEffect } from 'react';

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
  const currentLabel = currentRoute.label;
  const activeTo = currentRoute.activeTo;

  return (
    <nav className="flex items-center justify-between py-6">
      <div className="relative" ref={ref}>
        <button
          onClick={() => setOpen(!open)}
          className="glass-pill font-body text-xs font-medium tracking-wider text-text-primary cursor-pointer hover:bg-white/70 transition-colors flex items-center gap-2"
        >
          AUTOLAB <span className="text-text-muted">||</span>
          <span className="text-text-secondary font-normal ml-1">{currentLabel}</span>
          <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" className={`text-text-muted transition-transform ${open ? 'rotate-180' : ''}`}>
            <path d="m6 9 6 6 6-6" />
          </svg>
        </button>

        {open && (
          <div className="absolute top-full left-0 mt-2 w-[280px] glass-panel p-3 z-50 shadow-lg">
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

      <div className="flex items-center gap-3">
        <div className="glass-pill font-body text-[10px] font-medium tracking-wider text-text-muted">
          V 1.0
        </div>
        <div className="glass-pill font-body text-[10px] font-medium tracking-wider text-forest">
          SYSTEM NOMINAL
        </div>
      </div>
    </nav>
  );
}
