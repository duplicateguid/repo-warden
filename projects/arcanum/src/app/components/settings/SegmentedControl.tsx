export function SegmentedControl<T extends string>({
  value,
  options,
  onChange,
  ariaLabel,
}: Readonly<{
  value: T;
  options: { value: T; label: string }[];
  onChange: (value: T) => void;
  ariaLabel: string;
}>) {
  return (
    <fieldset aria-label={ariaLabel} className="flex min-w-0 items-center gap-1 rounded-lg bg-[var(--arc-bg-deep)] border border-[var(--arc-border)]/50 p-1">
      {options.map((opt) => {
        const active = opt.value === value;
        return (
          <button
            key={opt.value}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.value)}
            className={`flex-1 px-3 py-1.5 rounded-md text-xs font-medium transition-colors ${
              active
                ? 'bg-[var(--arc-accent-cyan)]/15 text-[var(--arc-accent-cyan)] ring-1 ring-[var(--arc-accent-cyan)]/40'
                : 'text-[var(--arc-text-muted)] hover:text-[var(--arc-text-primary)]'
            }`}
          >
            {opt.label}
          </button>
        );
      })}
    </fieldset>
  );
}
