import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Breadcrumb,
  BreadcrumbEllipsis,
  BreadcrumbItem,
  BreadcrumbLink,
  BreadcrumbList,
  BreadcrumbPage,
  BreadcrumbSeparator,
} from './breadcrumb';

describe('Breadcrumb', () => {
  it('renders every breadcrumb part with default and custom separators', async () => {
    const user = userEvent.setup();
    const onClick = vi.fn((event) => event.preventDefault());
    const { container } = render(
      <Breadcrumb className="custom-breadcrumb">
        <BreadcrumbList className="custom-list">
          <BreadcrumbItem className="custom-item">
            <BreadcrumbLink href="/" onClick={onClick} className="custom-link">Home</BreadcrumbLink>
          </BreadcrumbItem>
          <BreadcrumbSeparator className="custom-separator" />
          <BreadcrumbItem>
            <BreadcrumbEllipsis className="custom-ellipsis" />
          </BreadcrumbItem>
          <BreadcrumbSeparator>•</BreadcrumbSeparator>
          <BreadcrumbItem>
            <BreadcrumbLink asChild>
              <a href="/projects">Projects</a>
            </BreadcrumbLink>
          </BreadcrumbItem>
          <BreadcrumbItem>
            <BreadcrumbPage className="custom-page">Arcanum</BreadcrumbPage>
          </BreadcrumbItem>
        </BreadcrumbList>
      </Breadcrumb>,
    );

    expect(screen.getByRole('navigation', { name: /breadcrumb/i })).toHaveAttribute('data-slot', 'breadcrumb');
    expect(container.querySelector('[data-slot="breadcrumb-list"]')).toHaveClass('flex', 'custom-list');
    expect(container.querySelector('[data-slot="breadcrumb-item"]')).toHaveClass('inline-flex', 'custom-item');
    expect(screen.getByRole('link', { name: 'Home' })).toHaveAttribute('data-slot', 'breadcrumb-link');
    expect(screen.getByRole('link', { name: 'Home' })).toHaveClass('custom-link');
    expect(container.querySelectorAll('[data-slot="breadcrumb-separator"]')).toHaveLength(2);
    expect(container.querySelector('[data-slot="breadcrumb-separator"]')).toHaveClass('custom-separator');
    expect(screen.getByText('•')).toHaveAttribute('data-slot', 'breadcrumb-separator');
    expect(container.querySelector('[data-slot="breadcrumb-ellipsis"]')).toHaveClass('custom-ellipsis');
    expect(screen.getByText('More')).toHaveClass('sr-only');
    expect(screen.getByRole('link', { name: 'Projects' })).toHaveAttribute('data-slot', 'breadcrumb-link');
    expect(screen.getByText('Arcanum')).toHaveAttribute('aria-current', 'page');
    expect(screen.getByText('Arcanum')).toHaveClass('custom-page');

    await user.click(screen.getByRole('link', { name: 'Home' }));
    expect(onClick).toHaveBeenCalledOnce();
  });
});
