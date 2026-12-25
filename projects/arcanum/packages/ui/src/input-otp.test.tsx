import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from './input-otp';

describe('InputOTP', () => {
  // input-otp schedules unguarded real timers (0/2000/5000/6000ms) that outlive this
  // file's environment and call setState into a torn-down jsdom, surfacing as an
  // intermittent "window is not defined" unhandled error blamed on whichever file is
  // running at the time. Fake timers keep them inside the test's own lifetime.
  //
  // The fix is structural, not statistical: a faked timer is never handed to the real
  // event loop, so it cannot fire after teardown. Counting clean runs could not
  // establish this — at the measured ~1-in-8 rate it takes 23 consecutive green runs
  // to reach 95%, and the 16 that were run reach only 88%. The assertion below proves
  // the mechanism directly instead, and fails loudly if the fake timers are ever
  // removed and the leak silently returns.
  beforeEach(() => {
    vi.useFakeTimers();
  });

  afterEach(() => {
    vi.clearAllTimers();
    vi.useRealTimers();
  });

  it('captures the library timers that would otherwise outlive this file', () => {
    render(
      <InputOTP maxLength={2} aria-label="Leak probe">
        <InputOTPGroup>
          <InputOTPSlot index={0} />
          <InputOTPSlot index={1} />
        </InputOTPGroup>
      </InputOTP>,
    );

    // Non-zero proves the component really does schedule timers and that this file's
    // fake-timer scope is the thing holding them, rather than the leak having quietly
    // moved elsewhere.
    expect(vi.getTimerCount()).toBeGreaterThan(0);
  });

  it('renders groups, slots, a separator, and mirrors typed digits into slot context', async () => {
    Object.defineProperty(document, 'elementFromPoint', {
      configurable: true,
      value: () => null,
    });
    const { container } = render(
      <InputOTP maxLength={4} aria-label="Security code">
        <InputOTPGroup>
          <InputOTPSlot index={0} />
          <InputOTPSlot index={1} />
        </InputOTPGroup>
        <InputOTPSeparator />
        <InputOTPGroup>
          <InputOTPSlot index={2} />
          <InputOTPSlot index={3} />
        </InputOTPGroup>
      </InputOTP>,
    );

    const input = screen.getByRole('textbox', { name: 'Security code' }) as HTMLInputElement;
    expect(container.querySelectorAll('[data-slot="input-otp-slot"]')).toHaveLength(4);
    expect(screen.getByRole('separator')).toHaveAttribute('data-slot', 'input-otp-separator');

    fireEvent.change(input, { target: { value: '1234' } });
    expect(input).toHaveValue('1234');
    const slots = Array.from(container.querySelectorAll('[data-slot="input-otp-slot"]'));
    expect(slots.map((slot) => slot.textContent).join('')).toBe('1234');
  });
});
