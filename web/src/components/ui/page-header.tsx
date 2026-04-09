interface PageHeaderProps {
  label: string;
  heroValue?: string | number;
  heroSuffix?: string;
}

export function PageHeader({ label, heroValue, heroSuffix }: PageHeaderProps) {
  return (
    <div className="mb-8">
      <p className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-secondary mb-2">
        {label}
      </p>
      {heroValue !== undefined && (
        <div className="flex items-baseline gap-3">
          <h1 className="font-editorial text-[56px] font-light leading-none text-text-primary">
            {typeof heroValue === 'number' ? heroValue.toLocaleString() : heroValue}
          </h1>
          {heroSuffix && (
            <span className="font-body text-sm text-text-secondary">{heroSuffix}</span>
          )}
        </div>
      )}
    </div>
  );
}
