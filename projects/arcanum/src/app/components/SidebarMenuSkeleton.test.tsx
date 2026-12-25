import { afterEach, describe, expect, it, vi } from 'vitest';
import { render } from '@testing-library/react';
import { SidebarMenuSkeleton } from '../../../packages/ui/src/sidebar';

describe('SidebarMenuSkeleton', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it('derives the skeleton text width from Web Crypto', () => {
    const getRandomValues = vi.fn((array: Uint32Array) => {
      array[0] = 7;
      return array;
    });
    vi.stubGlobal('crypto', { getRandomValues });

    const { container } = render(<SidebarMenuSkeleton showIcon />);

    expect(getRandomValues).toHaveBeenCalledTimes(1);
    expect(container.querySelector('[data-sidebar="menu-skeleton-icon"]')).not.toBeNull();
    expect(container.querySelector<HTMLElement>('[data-sidebar="menu-skeleton-text"]')).toHaveStyle({
      '--skeleton-width': '57%',
    });
  });

  it('uses a fixed fallback width when Web Crypto is unavailable', () => {
    vi.stubGlobal('crypto', undefined);

    const { container } = render(<SidebarMenuSkeleton />);

    expect(container.querySelector<HTMLElement>('[data-sidebar="menu-skeleton-text"]')).toHaveStyle({
      '--skeleton-width': '70%',
    });
  });
});
