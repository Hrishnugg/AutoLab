import {
  createRouter,
  createRootRoute,
  createRoute,
  redirect,
} from '@tanstack/react-router';
import { RootLayout } from '@/components/layout/root-layout';
import { JobsPage } from '@/routes/jobs/index';
import { JobDetailPage } from '@/routes/jobs/$jobId';
import { ArtifactsPage } from '@/routes/artifacts/index';
import { ArtifactDetailPage } from '@/routes/artifacts/$artifactId';
import { AuditPage } from '@/routes/audit/index';
import { ResearchPage } from '@/routes/research/index';
import { ExperimentsPage } from '@/routes/experiments/index';
import { ExperimentDetailPage } from '@/routes/experiments/$experimentId';
import { MemorySearchPage } from '@/routes/memory/index';
import { LLMObservabilityPage } from '@/routes/llm/index';
import { ManifestExplorerPage } from '@/routes/manifests/index';
import { ManifestDetailPage } from '@/routes/manifests/$manifestId';
import { StrategicCouncilPage } from '@/routes/council/index';
import { EntityListsPage } from '@/routes/entities/index';
import { TasteAnalyticsPage } from '@/routes/taste/index';
import { TasteDeepDivePage } from '@/routes/taste/deep-dive';
import { PipelineDashboardPage } from '@/routes/dashboard/index';
import { ProposalReviewPage } from '@/routes/proposals/index';
import { ThreadOverviewPage } from '@/routes/threads/index';
import { DiscoveryCommandCenterPage } from '@/routes/discovery/index';

interface JobsSearch {
  status?: string;
  workflow_kind?: string;
  target_kind?: string;
}

interface ArtifactsSearch {
  artifact_kind?: string;
  owner_kind?: string;
}

interface AuditSearch {
  actor_kind?: string;
  event_type?: string;
}

interface ResearchSearch {
  source?: string;
  status?: string;
}

interface ExperimentsSearch {
  status?: string;
}

interface MemorySearch {
  q?: string;
}

interface LLMSearch {
  prompt_role?: string;
  model_provider?: string;
  status?: string;
}

interface EntitiesSearch {
  tab?: string;
}

interface ManifestsSearch {
  scope?: string;
}

const rootRoute = createRootRoute({
  component: RootLayout,
});

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  beforeLoad: () => {
    throw redirect({ to: '/dashboard' });
  },
});

const jobsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/jobs',
  validateSearch: (search: Record<string, unknown>): JobsSearch => ({
    status: (search.status as string) || undefined,
    workflow_kind: (search.workflow_kind as string) || undefined,
    target_kind: (search.target_kind as string) || undefined,
  }),
  component: JobsPage,
});

const jobDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/jobs/$jobId',
  component: JobDetailPage,
});

const artifactsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/artifacts',
  validateSearch: (search: Record<string, unknown>): ArtifactsSearch => ({
    artifact_kind: (search.artifact_kind as string) || undefined,
    owner_kind: (search.owner_kind as string) || undefined,
  }),
  component: ArtifactsPage,
});

const artifactDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/artifacts/$artifactId',
  component: ArtifactDetailPage,
});

const auditRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/audit',
  validateSearch: (search: Record<string, unknown>): AuditSearch => ({
    actor_kind: (search.actor_kind as string) || undefined,
    event_type: (search.event_type as string) || undefined,
  }),
  component: AuditPage,
});

const researchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/research',
  validateSearch: (search: Record<string, unknown>): ResearchSearch => ({
    source: (search.source as string) || undefined,
    status: (search.status as string) || undefined,
  }),
  component: ResearchPage,
});

const experimentsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/experiments',
  validateSearch: (search: Record<string, unknown>): ExperimentsSearch => ({
    status: (search.status as string) || undefined,
  }),
  component: ExperimentsPage,
});

const experimentDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/experiments/$experimentId',
  component: ExperimentDetailPage,
});

const memoryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/memory',
  validateSearch: (search: Record<string, unknown>): MemorySearch => ({
    q: (search.q as string) || undefined,
  }),
  component: MemorySearchPage,
});

const llmRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/llm',
  validateSearch: (search: Record<string, unknown>): LLMSearch => ({
    prompt_role: (search.prompt_role as string) || undefined,
    model_provider: (search.model_provider as string) || undefined,
    status: (search.status as string) || undefined,
  }),
  component: LLMObservabilityPage,
});

const manifestsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/manifests',
  validateSearch: (search: Record<string, unknown>): ManifestsSearch => ({
    scope: (search.scope as string) || undefined,
  }),
  component: ManifestExplorerPage,
});

const manifestDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/manifests/$manifestId',
  component: ManifestDetailPage,
});

const legacyManifestRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/manifest',
  beforeLoad: () => {
    throw redirect({ to: '/manifests' });
  },
});

const councilRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/council',
  component: StrategicCouncilPage,
});

const entitiesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/entities',
  validateSearch: (search: Record<string, unknown>): EntitiesSearch => ({
    tab: (search.tab as string) || undefined,
  }),
  component: EntityListsPage,
});

const tasteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/taste',
  component: TasteAnalyticsPage,
});

const dashboardRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/dashboard',
  component: PipelineDashboardPage,
});

const proposalDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/proposals/$proposalId',
  component: ProposalReviewPage,
});

const routeTree = rootRoute.addChildren([
  indexRoute,
  dashboardRoute,
  jobsRoute,
  jobDetailRoute,
  artifactsRoute,
  artifactDetailRoute,
  auditRoute,
  researchRoute,
  experimentsRoute,
  experimentDetailRoute,
  memoryRoute,
  llmRoute,
  manifestsRoute,
  manifestDetailRoute,
  legacyManifestRoute,
  councilRoute,
  entitiesRoute,
  tasteRoute,
  proposalDetailRoute,
  createRoute({
    getParentRoute: () => rootRoute,
    path: '/threads/$threadId',
    component: ThreadOverviewPage,
  }),
  createRoute({
    getParentRoute: () => rootRoute,
    path: '/discovery',
    component: DiscoveryCommandCenterPage,
  }),
  createRoute({
    getParentRoute: () => rootRoute,
    path: '/taste/deep-dive',
    component: TasteDeepDivePage,
  }),
]);

export const router = createRouter({ routeTree });

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
