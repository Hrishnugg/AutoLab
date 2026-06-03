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
import { EngineerSessionsPage } from '@/routes/engineer-sessions/index';
import { EngineerSessionDetailPage } from '@/routes/engineer-sessions/$sessionId';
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
import { AdminTokensPage } from '@/routes/admin-tokens/index';
import {
  ArtifactsSearchSchema,
  AuditSearchSchema,
  EntitiesSearchSchema,
  ExperimentsSearchSchema,
  JobsSearchSchema,
  LLMSearchSchema,
  ManifestsSearchSchema,
  MemorySearchParamsSchema,
  ResearchSearchSchema,
  parseSearch,
} from '@/lib/schemas/search';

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
  validateSearch: (search: Record<string, unknown>) => parseSearch(JobsSearchSchema, search),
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
  validateSearch: (search: Record<string, unknown>) => parseSearch(ArtifactsSearchSchema, search),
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
  validateSearch: (search: Record<string, unknown>) => parseSearch(AuditSearchSchema, search),
  component: AuditPage,
});

const researchRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/research',
  validateSearch: (search: Record<string, unknown>) => parseSearch(ResearchSearchSchema, search),
  component: ResearchPage,
});

const experimentsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/experiments',
  validateSearch: (search: Record<string, unknown>) => parseSearch(ExperimentsSearchSchema, search),
  component: ExperimentsPage,
});

const experimentDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/experiments/$experimentId',
  component: ExperimentDetailPage,
});

const engineerSessionsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/engineer-sessions',
  component: EngineerSessionsPage,
});

const engineerSessionDetailRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/engineer-sessions/$sessionId',
  component: EngineerSessionDetailPage,
});

const memoryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/memory',
  validateSearch: (search: Record<string, unknown>) => parseSearch(MemorySearchParamsSchema, search),
  component: MemorySearchPage,
});

const llmRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/llm',
  validateSearch: (search: Record<string, unknown>) => parseSearch(LLMSearchSchema, search),
  component: LLMObservabilityPage,
});

const manifestsRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/manifests',
  validateSearch: (search: Record<string, unknown>) => parseSearch(ManifestsSearchSchema, search),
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
  validateSearch: (search: Record<string, unknown>) => parseSearch(EntitiesSearchSchema, search),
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
  engineerSessionsRoute,
  engineerSessionDetailRoute,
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
  createRoute({
    getParentRoute: () => rootRoute,
    path: '/admin/tokens',
    component: AdminTokensPage,
  }),
]);

export const router = createRouter({ routeTree });

declare module '@tanstack/react-router' {
  interface Register {
    router: typeof router;
  }
}
