import { useInfiniteQuery } from '@tanstack/react-query';
import { fetchApi } from './api-client';
import type { CursorPage } from '@/types/common';

interface UseCursorQueryOptions<TFilters> {
  queryKey: readonly unknown[];
  endpoint: string;
  filters: TFilters;
  enabled?: boolean;
}

export function useCursorQuery<TItem, TFilters extends Record<string, unknown>>(
  options: UseCursorQueryOptions<TFilters>,
) {
  const query = useInfiniteQuery({
    queryKey: options.queryKey,
    queryFn: ({ pageParam }) =>
      fetchApi<CursorPage<TItem>>(options.endpoint, {
        ...options.filters,
        cursor: pageParam || undefined,
      } as Record<string, string | number | boolean | undefined>),
    initialPageParam: '' as string,
    getNextPageParam: (lastPage) => lastPage.next_cursor ?? undefined,
    enabled: options.enabled,
  });

  const items = query.data?.pages.flatMap((page) => page.items) ?? [];

  return {
    items,
    fetchNextPage: query.fetchNextPage,
    hasNextPage: query.hasNextPage,
    isFetchingNextPage: query.isFetchingNextPage,
    isLoading: query.isLoading,
    isError: query.isError,
    error: query.error,
  };
}
