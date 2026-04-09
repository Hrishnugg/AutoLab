interface CursorPaginationProps {
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  onLoadMore: () => void;
  itemCount: number;
}

export function CursorPagination({
  hasNextPage,
  isFetchingNextPage,
  onLoadMore,
  itemCount,
}: CursorPaginationProps) {
  if (!hasNextPage && itemCount === 0) return null;

  return (
    <div className="flex items-center justify-between pt-4 px-1">
      <span className="font-body text-xs text-text-muted">
        {itemCount} {itemCount === 1 ? 'job' : 'jobs'} loaded
      </span>
      {hasNextPage && (
        <button
          onClick={onLoadMore}
          disabled={isFetchingNextPage}
          className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors cursor-pointer disabled:opacity-50"
        >
          {isFetchingNextPage ? 'Loading...' : 'Load more'}
        </button>
      )}
    </div>
  );
}
