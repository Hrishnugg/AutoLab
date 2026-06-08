import { useQuery } from '@tanstack/react-query';
import { fetchApiParsed } from '@/lib/api-client';
import { queryKeys } from '@/lib/query-keys';
import {
  CriticReviewsEnvelopeSchema,
  EngineerIterationsEnvelopeSchema,
  EngineerSessionDetailEnvelopeSchema,
  EngineerSessionEnvelopeSchema,
  EngineerSessionsEnvelopeSchema,
  EngineerToolCallsEnvelopeSchema,
} from '@/lib/schemas/engineer';

const RUNNING_REFETCH_INTERVAL_MS = 5_000;

export interface EngineerSessionListFilters {
  status?: string;
  limit?: number;
}

export function useEngineerSessionsList(filters: EngineerSessionListFilters = {}) {
  const normalizedFilters = {
    status: filters.status ?? '',
    limit: filters.limit ?? 50,
  };
  return useQuery({
    queryKey: queryKeys.engineerSessions.list(normalizedFilters),
    queryFn: () => fetchApiParsed(
      '/api/v1/engineer-sessions',
      {
        limit: normalizedFilters.limit,
        ...(normalizedFilters.status ? { status: normalizedFilters.status } : {}),
      },
      EngineerSessionsEnvelopeSchema,
    ),
    staleTime: 3_000,
    refetchInterval: RUNNING_REFETCH_INTERVAL_MS,
  });
}

export function useEngineerSessionDetail(sessionId: string | undefined, poll = false) {
  return useQuery({
    queryKey: sessionId
      ? queryKeys.engineerSessions.detail(sessionId)
      : queryKeys.engineerSessions.detail(''),
    queryFn: () => fetchApiParsed(
      `/api/v1/engineer-sessions/${sessionId}`,
      undefined,
      EngineerSessionDetailEnvelopeSchema,
    ),
    enabled: Boolean(sessionId),
    staleTime: 3_000,
    refetchInterval: poll ? RUNNING_REFETCH_INTERVAL_MS : false,
  });
}

export function useEngineerSessionForExperiment(experimentId: string | undefined) {
  return useQuery({
    queryKey: experimentId
      ? queryKeys.engineerSessions.forExperiment(experimentId)
      : queryKeys.engineerSessions.forExperiment(''),
    queryFn: () => fetchApiParsed(
      `/api/v1/experiments/${experimentId}/engineer-session`,
      undefined,
      EngineerSessionEnvelopeSchema,
    ),
    enabled: Boolean(experimentId),
    staleTime: 3_000,
    refetchInterval: (query) => (
      query.state.data?.session?.status === 'running' ? RUNNING_REFETCH_INTERVAL_MS : false
    ),
  });
}

export function useEngineerIterations(sessionId: string | undefined, poll = false) {
  return useQuery({
    queryKey: sessionId
      ? queryKeys.engineerSessions.iterations(sessionId)
      : queryKeys.engineerSessions.iterations(''),
    queryFn: () => fetchApiParsed(
      `/api/v1/engineer-sessions/${sessionId}/iterations`,
      undefined,
      EngineerIterationsEnvelopeSchema,
    ),
    enabled: Boolean(sessionId),
    staleTime: 3_000,
    refetchInterval: poll ? RUNNING_REFETCH_INTERVAL_MS : false,
  });
}

export function useCriticReviews(iterationId: string | undefined, poll = false) {
  return useQuery({
    queryKey: iterationId
      ? queryKeys.criticReviews.byIteration(iterationId)
      : queryKeys.criticReviews.byIteration(''),
    queryFn: () => fetchApiParsed(
      `/api/v1/engineer-iterations/${iterationId}/critic-reviews`,
      undefined,
      CriticReviewsEnvelopeSchema,
    ),
    enabled: Boolean(iterationId),
    staleTime: 3_000,
    refetchInterval: poll ? RUNNING_REFETCH_INTERVAL_MS : false,
  });
}

export function useEngineerToolCalls(iterationId: string | undefined, limit = 5, poll = false) {
  return useQuery({
    queryKey: iterationId
      ? queryKeys.engineerToolCalls.byIteration(iterationId, limit)
      : queryKeys.engineerToolCalls.byIteration('', limit),
    queryFn: () => fetchApiParsed(
      `/api/v1/engineer-iterations/${iterationId}/tool-calls`,
      { limit },
      EngineerToolCallsEnvelopeSchema,
    ),
    enabled: Boolean(iterationId),
    staleTime: 2_000,
    refetchInterval: poll ? RUNNING_REFETCH_INTERVAL_MS : false,
  });
}
