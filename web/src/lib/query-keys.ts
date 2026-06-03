import type { ListJobsParams } from '@/types/jobs';

export const queryKeys = {
  jobs: {
    all: ['jobs'] as const,
    list: (filters: Omit<ListJobsParams, 'cursor'>) =>
      ['jobs', 'list', filters] as const,
    detail: (id: string) => ['jobs', 'detail', id] as const,
  },
  engineerSessions: {
    all: ['engineer-sessions'] as const,
    list: (filters: { status?: string; limit?: number }) => ['engineer-sessions', 'list', filters] as const,
    detail: (sessionId: string) => ['engineer-sessions', 'detail', sessionId] as const,
    forExperiment: (experimentId: string) => ['engineer-sessions', 'for-experiment', experimentId] as const,
    iterations: (sessionId: string) => ['engineer-sessions', sessionId, 'iterations'] as const,
  },
  criticReviews: {
    byIteration: (iterationId: string) => ['critic-reviews', 'by-iteration', iterationId] as const,
  },
  engineerToolCalls: {
    byIteration: (iterationId: string, limit: number) => ['engineer-tool-calls', 'by-iteration', iterationId, limit] as const,
  },
};
