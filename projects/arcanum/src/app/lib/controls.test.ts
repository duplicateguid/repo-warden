// @vitest-environment node
import { describe, it, expect } from 'vitest';
import {
  ACCENT_FILL,
  ACTION_INK,
  TOOLBAR_BUTTON_BASE,
  TOOLBAR_ICON,
  TOOLBAR_PRIMARY,
  TOOLBAR_SECONDARY,
  toolbarToggle,
  toolbarIconButton,
  sectionIconButton,
} from './controls';

describe('toolbar control vocabulary', () => {
  it.each([
    { name: 'primary', cls: TOOLBAR_PRIMARY },
    { name: 'secondary', cls: TOOLBAR_SECONDARY },
    { name: 'toggle (off)', cls: toolbarToggle(false) },
    { name: 'toggle (on)', cls: toolbarToggle(true) },
  ])('$name shares the single toolbar geometry', ({ cls }) => {
    expect(cls).toContain(TOOLBAR_BUTTON_BASE);
    expect(cls).toContain('h-9');
    expect(cls).toContain('rounded-md');
    // A 1px border everywhere: `border-2` was the drift this module replaced.
    expect(cls).not.toContain('border-2');
  });

  it.each([
    { name: 'primary', cls: TOOLBAR_PRIMARY },
    { name: 'secondary', cls: TOOLBAR_SECONDARY },
    { name: 'toggle (off)', cls: toolbarToggle(false) },
    { name: 'toggle (on)', cls: toolbarToggle(true) },
  ])('$name uses theme tokens rather than literal colors', ({ cls }) => {
    expect(cls).not.toMatch(/#[0-9a-f]{3,8}\b/i);
    expect(cls).toMatch(/var\(--arc-/);
  });

  it.each([
    { name: 'primary', cls: TOOLBAR_PRIMARY },
    { name: 'secondary', cls: TOOLBAR_SECONDARY },
  ])('$name animates only colors, never layout or `all`', ({ cls }) => {
    expect(cls).toContain('transition-colors');
    expect(cls).not.toContain('transition-all');
    expect(cls).toContain('var(--arc-duration-instant)');
  });

  it('gives only the primary role a solid accent fill', () => {
    expect(TOOLBAR_PRIMARY).toContain('bg-[var(--arc-accent-cyan)]');
    expect(TOOLBAR_SECONDARY).not.toContain('bg-[var(--arc-accent-cyan)]');
  });

  it('tints an active toggle instead of filling it, so it cannot rival the primary', () => {
    const on = toolbarToggle(true);

    // The fill is the shared 10% opaque mix, not a bare alpha tint. It used to be
    // `bg-[var(--arc-accent-cyan)]/15` with cyan ink, which put the label in the same
    // accent that tinted it -- the defect this vocabulary exists to remove. The mix is
    // quieter than the old tint, so the "cannot rival the primary" intent still holds.
    expect(on).toContain(ACCENT_FILL.cyan);
    expect(on).toContain(ACTION_INK);
    // Not the primary's solid fill or its inverted ink.
    expect(on).not.toContain('bg-[var(--arc-accent-cyan)] ');
    expect(on).not.toContain('text-[var(--arc-bg-deep)]');
    // And never the accent as label ink.
    expect(on).not.toContain('text-[var(--arc-accent-cyan)]');
  });

  it('distinguishes the two toggle states', () => {
    expect(toolbarToggle(true)).not.toEqual(toolbarToggle(false));
  });

  it('sizes toolbar icons once and prevents them collapsing in flex rows', () => {
    expect(TOOLBAR_ICON).toBe('w-4 h-4 shrink-0');
  });

  it.each([
    { name: 'off', on: false },
    { name: 'on', on: true },
  ])('renders the icon-only variant square and centered when $name', ({ on }) => {
    const cls = toolbarIconButton(on);

    expect(cls).toContain('w-9');
    expect(cls).toContain('h-9');
    expect(cls).toContain('px-0');
    expect(cls).toContain('justify-center');
    expect(cls).toContain(toolbarToggle(on));
  });

  it.each([false, true])('renders the section-line icon button small and square when on=%s', (on) => {
    const cls = sectionIconButton(on);

    expect(cls).toContain('h-7');
    expect(cls).toContain('w-7');
    expect(cls).not.toContain('h-9');
  });

  it('tints the section-line icon button only when on', () => {
    expect(sectionIconButton(true)).not.toEqual(sectionIconButton());
    expect(sectionIconButton()).toEqual(sectionIconButton(false));
  });

  it('defaults the icon-only variant to the inactive state', () => {
    expect(toolbarIconButton()).toEqual(toolbarIconButton(false));
  });

  it('disables interactive affordances on disabled controls', () => {
    expect(TOOLBAR_BUTTON_BASE).toContain('disabled:opacity-50');
    expect(TOOLBAR_BUTTON_BASE).toContain('disabled:cursor-not-allowed');
  });
});
