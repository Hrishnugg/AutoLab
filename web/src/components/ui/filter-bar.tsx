interface FilterOption {
  value: string;
  label: string;
}

interface FilterGroupProps {
  label: string;
  options: FilterOption[];
  value: string;
  onChange: (value: string) => void;
}

function FilterPill({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      className={`
        glass-pill font-body text-xs font-medium transition-all cursor-pointer
        ${active
          ? 'bg-white/70 text-text-primary shadow-sm'
          : 'text-text-secondary hover:text-text-primary hover:bg-white/60'
        }
      `}
    >
      {label}
    </button>
  );
}

export function FilterPillGroup({ label, options, value, onChange }: FilterGroupProps) {
  return (
    <div className="flex items-center gap-2">
      <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-muted mr-1">
        {label}
      </span>
      <div className="flex items-center gap-1">
        {options.map((opt) => (
          <FilterPill
            key={opt.value}
            label={opt.label}
            active={value === opt.value}
            onClick={() => onChange(opt.value)}
          />
        ))}
      </div>
    </div>
  );
}

export function FilterSelect({
  label,
  options,
  value,
  onChange,
}: FilterGroupProps) {
  return (
    <div className="flex items-center gap-2">
      <span className="font-body text-[11px] font-medium uppercase tracking-[0.06em] text-text-muted">
        {label}
      </span>
      <select
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="glass-pill font-body text-xs font-medium text-text-secondary bg-transparent outline-none cursor-pointer appearance-none pr-6"
        style={{ backgroundImage: `url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='12' height='12' viewBox='0 0 24 24' fill='none' stroke='%236A6A6A' stroke-width='2'%3E%3Cpath d='m6 9 6 6 6-6'/%3E%3C/svg%3E")`, backgroundRepeat: 'no-repeat', backgroundPosition: 'right 8px center' }}
      >
        {options.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.label}
          </option>
        ))}
      </select>
    </div>
  );
}
