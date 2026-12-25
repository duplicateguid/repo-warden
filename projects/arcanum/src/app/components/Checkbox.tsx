import type { ComponentPropsWithoutRef } from 'react';
import { Check } from 'lucide-react';

type CheckboxProps = Omit<ComponentPropsWithoutRef<'input'>, 'type'>;

/**
 * Themed checkbox matching the zen glass aesthetic: a frosted, subtly-bordered
 * box that fills with the cyan accent and shows a crisp check when selected.
 *
 * A real (visually-hidden) `<input type="checkbox">` drives keyboard focus,
 * label association and form semantics; the visible box is a sibling whose
 * appearance is derived from the controlled `checked` prop. Any `className`
 * is applied to the outer wrapper (use it for layout, sizing or
 * `pointer-events-none` when an ancestor owns the toggle).
 */
export function Checkbox({ checked, className, ...props }: Readonly<CheckboxProps>) {
  return (
    <span className={`relative inline-flex h-4 w-4 shrink-0 ${className ?? ''}`}>
      <input
        type="checkbox"
        checked={checked}
        className="peer absolute inset-0 z-10 m-0 cursor-pointer opacity-0 disabled:cursor-not-allowed"
        {...props}
      />
      <span
        aria-hidden="true"
        className={`flex h-full w-full items-center justify-center rounded-[5px] border transition-colors peer-focus-visible:ring-2 peer-focus-visible:ring-[var(--arc-accent-cyan)]/40 peer-disabled:opacity-40 ${
          checked
            ? 'bg-[var(--arc-accent-cyan)]/90 border-[var(--arc-accent-cyan)]'
            : 'bg-[var(--arc-bg-surface)]/40 border-[var(--arc-border)]'
        }`}
      >
        {checked && <Check className="h-3 w-3 text-[var(--arc-bg-deep)]" strokeWidth={3} />}
      </span>
    </span>
  );
}
