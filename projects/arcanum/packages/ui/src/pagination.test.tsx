import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Pagination,
  PaginationContent,
  PaginationEllipsis,
  PaginationItem,
  PaginationLink,
  PaginationNext,
  PaginationPrevious,
} from './pagination';

describe('Pagination', () => {
  it('renders links, previous/next aria-labels, active state, and ellipsis', async () => {
    const user = userEvent.setup();
    const onPage = vi.fn((event) => event.preventDefault());
    const { container } = render(
      <Pagination className="custom-pagination">
        <PaginationContent className="custom-content">
          <PaginationItem>
            <PaginationPrevious href="/page/1" onClick={onPage} className="custom-prev" />
          </PaginationItem>
          <PaginationItem>
            <PaginationLink href="/page/1" size="default">1</PaginationLink>
          </PaginationItem>
          <PaginationItem>
            <PaginationLink href="/page/2" isActive className="custom-active">2</PaginationLink>
          </PaginationItem>
          <PaginationItem>
            <PaginationEllipsis className="custom-ellipsis" />
          </PaginationItem>
          <PaginationItem>
            <PaginationNext href="/page/3" className="custom-next" />
          </PaginationItem>
        </PaginationContent>
      </Pagination>,
    );

    expect(screen.getByRole('navigation', { name: /pagination/i })).toHaveAttribute('data-slot', 'pagination');
    expect(screen.getByRole('navigation', { name: /pagination/i })).toHaveClass('custom-pagination');
    expect(container.querySelector('[data-slot="pagination-content"]')).toHaveClass('flex', 'custom-content');
    expect(container.querySelectorAll('[data-slot="pagination-item"]')).toHaveLength(5);
    expect(screen.getByRole('link', { name: /go to previous page/i })).toHaveAttribute('href', '/page/1');
    expect(screen.getByRole('link', { name: /go to previous page/i })).toHaveClass('custom-prev');
    expect(screen.getByRole('link', { name: '1' })).not.toHaveAttribute('aria-current');
    expect(screen.getByRole('link', { name: '2' })).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('link', { name: '2' })).toHaveAttribute('data-active', 'true');
    expect(screen.getByRole('link', { name: '2' })).toHaveClass('custom-active');
    expect(screen.getByText('More pages')).toHaveClass('sr-only');
    expect(container.querySelector('[data-slot="pagination-ellipsis"]')).toHaveClass('custom-ellipsis');
    expect(screen.getByRole('link', { name: /go to next page/i })).toHaveAttribute('href', '/page/3');
    expect(screen.getByRole('link', { name: /go to next page/i })).toHaveClass('custom-next');

    await user.click(screen.getByRole('link', { name: /go to previous page/i }));
    expect(onPage).toHaveBeenCalledOnce();
  }, 10000);
});
