import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

vi.mock('@radix-ui/react-navigation-menu', () => ({
  Root: ({ children, ...props }: any) => <nav {...props}>{children}</nav>,
  List: ({ children, ...props }: any) => <ul {...props}>{children}</ul>,
  Item: ({ children, ...props }: any) => <li {...props}>{children}</li>,
  Trigger: ({ children, ...props }: any) => <button type="button" {...props}>{children}</button>,
  Content: ({ children, ...props }: any) => <div {...props}>{children}</div>,
  Viewport: (props: any) => <div {...props} />,
  Link: ({ children, onSelect, active, ...props }: any) => <a data-active={active ? 'true' : undefined} onClick={onSelect} {...props}>{children}</a>,
  Indicator: ({ children, ...props }: any) => <div {...props}>{children}</div>,
}));

import {
  NavigationMenu,
  NavigationMenuContent,
  NavigationMenuIndicator,
  NavigationMenuItem,
  NavigationMenuLink,
  NavigationMenuList,
  NavigationMenuTrigger,
  NavigationMenuViewport,
  navigationMenuTriggerStyle,
} from './navigation-menu';

describe('NavigationMenu', () => {
  it('renders every exported navigation menu part', async () => {
    const user = userEvent.setup();
    const onSelect = vi.fn((event) => event.preventDefault());
    const { container } = render(
      <NavigationMenu viewport={false} className="custom-menu">
        <NavigationMenuList className="custom-list">
          <NavigationMenuItem className="custom-item">
            <NavigationMenuTrigger className="custom-trigger">Products</NavigationMenuTrigger>
            <NavigationMenuContent className="custom-content">
              <NavigationMenuLink href="/alpha" active className="custom-link" onSelect={onSelect}>
                Alpha product
              </NavigationMenuLink>
            </NavigationMenuContent>
          </NavigationMenuItem>
          <NavigationMenuItem>
            <NavigationMenuLink href="/docs">Docs</NavigationMenuLink>
          </NavigationMenuItem>
          <NavigationMenuIndicator className="custom-indicator" />
        </NavigationMenuList>
        <NavigationMenuViewport className="custom-viewport" />
      </NavigationMenu>,
    );

    expect(container.querySelector('[data-slot="navigation-menu"]')).toHaveAttribute('data-viewport', 'false');
    expect(container.querySelector('[data-slot="navigation-menu"]')).toHaveClass('custom-menu');
    expect(container.querySelector('[data-slot="navigation-menu-list"]')).toHaveClass('custom-list');
    expect(container.querySelector('[data-slot="navigation-menu-item"]')).toHaveClass('relative', 'custom-item');
    expect(screen.getByRole('button', { name: /products/i })).toHaveAttribute('data-slot', 'navigation-menu-trigger');
    expect(screen.getByRole('button', { name: /products/i })).toHaveClass('custom-trigger');
    expect(container.querySelector('[data-slot="navigation-menu-content"]')).toHaveClass('custom-content');
    expect(screen.getByRole('link', { name: 'Alpha product' })).toHaveAttribute('data-slot', 'navigation-menu-link');
    expect(screen.getByRole('link', { name: 'Alpha product' })).toHaveAttribute('data-active', 'true');
    expect(container.querySelector('[data-slot="navigation-menu-indicator"]')).toHaveClass('custom-indicator');
    expect(container.querySelector('[data-slot="navigation-menu-viewport"]')).toHaveClass('custom-viewport');
    expect(navigationMenuTriggerStyle()).toContain('inline-flex');

    await user.click(screen.getByRole('link', { name: 'Alpha product' }));
    expect(onSelect).toHaveBeenCalledOnce();
  });

  it('adds a viewport by default', () => {
    const { container } = render(
      <NavigationMenu>
        <NavigationMenuList />
      </NavigationMenu>,
    );

    expect(container.querySelector('[data-slot="navigation-menu"]')).toHaveAttribute('data-viewport', 'true');
    expect(container.querySelector('[data-slot="navigation-menu-viewport"]')).toBeInTheDocument();
  });
});
