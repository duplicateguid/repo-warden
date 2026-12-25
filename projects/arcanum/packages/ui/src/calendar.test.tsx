import { describe, expect, it, vi } from 'vitest';
import { act, render } from '@testing-library/react';
import { Calendar } from './calendar';

describe('Calendar', () => {
  it('renders a selected single-mode date and calls onSelect when a day is clicked', async () => {
    const onSelect = vi.fn();
    const { container } = render(<Calendar mode="single" month={new Date(2026, 0, 1)} selected={new Date(2026, 0, 15)} onSelect={onSelect} />);

    const buttons = Array.from(container.querySelectorAll('button'));
    const selected = buttons.find((button) => button.textContent === '15');
    expect(selected).toBeInTheDocument();

    act(() => {
      buttons.find((button) => button.textContent === '16')?.click();
    });
    expect(onSelect).toHaveBeenCalled();
  });

  it('supports range-mode class branches and outside days override', () => {
    const { container } = render(<Calendar mode="range" showOutsideDays={false} month={new Date(2026, 0, 1)} />);

    expect(container.firstElementChild).toHaveClass('p-3');
    expect(container.querySelector('[role="grid"]')).toBeInTheDocument();
  });

  // The classNames map silently drifted to react-day-picker v8's vocabulary
  // (`caption`, `nav_button`, `day_selected`, ...): 17 of 21 keys named elements
  // that no longer exist, so the styling was inert. Unknown keys are ignored at
  // runtime, and the behavioural tests above pass either way, so nothing caught
  // it. `tsc` now rejects an unknown key, but it cannot tell whether a *valid*
  // key was mapped to the right element - only the rendered DOM can.
  it('routes each classNames key to the element it is meant to style', () => {
    const { container } = render(
      <Calendar mode="single" month={new Date(2026, 0, 1)} selected={new Date(2026, 0, 15)} />,
    );

    expect(container.querySelector('[role="grid"]')).toHaveClass('border-collapse');

    expect(container.querySelector('th[scope="col"]')).toHaveClass('text-muted-foreground');

    const dayButton = Array.from(container.querySelectorAll('button')).find(
      (button) => button.textContent === '15',
    );
    // `day_button` styles the control, `selected` styles its gridcell wrapper.
    expect(dayButton).toHaveClass('size-8');
    expect(dayButton?.closest('[role="gridcell"]')).toHaveClass('bg-primary');

    const previous = container.querySelector('button[aria-label*="Previous Month"]');
    expect(previous).toHaveClass('size-7', 'left-1');
  });

  it('renders navigation chevrons in both orientations', () => {
    const { container } = render(<Calendar mode="single" month={new Date(2026, 0, 1)} />);

    // react-day-picker renders previous/next month nav buttons, each of which
    // mounts our CalendarChevron (left + right orientations).
    const svgs = container.querySelectorAll('button svg');
    expect(svgs.length).toBeGreaterThanOrEqual(2);
    expect(container.querySelectorAll('button svg.size-4').length).toBeGreaterThanOrEqual(2);
  });
});
