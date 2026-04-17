interface EmptyStateProps {
  message: string;
  actionLabel?: string;
  onAction?: () => void;
}

export function EmptyState({ message, actionLabel, onAction }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center justify-center py-16 px-8">
      <p className="font-body text-sm text-text-muted mb-4">{message}</p>
      {actionLabel && onAction && (
        <button
          onClick={onAction}
          className="glass-pill font-body text-xs font-medium text-text-secondary hover:text-text-primary transition-colors cursor-pointer"
        >
          {actionLabel}
        </button>
      )}
    </div>
  );
}
