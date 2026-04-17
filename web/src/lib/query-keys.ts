import type { ListJobsParams } from '@/types/jobs';

export const queryKeys = {
  jobs: {
    all: ['jobs'] as const,
    list: (filters: Omit<ListJobsParams, 'cursor'>) =>
      ['jobs', 'list', filters] as const,
    detail: (id: string) => ['jobs', 'detail', id] as const,
  },
};
