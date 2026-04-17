interface CursorPaginationProps {
  hasNextPage: boolean;
  isFetchingNextPage: boolean;
  onLoadMore: () => void;
  itemCount: number;
  itemLabelSingular?: string;
  itemLabelPlural?: string;
}

export function CursorPagination({
  hasNextPage,
  isFetchingNextPage,
  onLoadMore,
  itemCount,
  itemLabelSingular = 'job',
  itemLabelPlural = 'jobs',
}: CursorPaginationProps) {
  if (itemCount === 0) return null;

  return (
    <div className="flex items-center justify-between pt-4 px-1">
      <span className="font-body text-xs text-text-muted">
        {itemCount} {itemCount === 1 ? itemLabelSingular : itemLabelPlural} loaded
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
