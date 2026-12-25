import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from './table';

describe('Table', () => {
  it('renders all table sections, cells, caption, footer, and custom scope', async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    const { container } = render(
      <Table className="custom-table">
        <TableCaption className="custom-caption">Monthly spend</TableCaption>
        <TableHeader className="custom-header">
          <TableRow className="custom-row">
            <TableHead className="custom-head">Name</TableHead>
            <TableHead scope="row" className="custom-row-head">Amount</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody className="custom-body">
          <TableRow data-state="selected">
            <TableCell className="custom-cell">
              <button type="button" onClick={onClick}>Infrastructure</button>
            </TableCell>
            <TableCell>$42</TableCell>
          </TableRow>
        </TableBody>
        <TableFooter className="custom-footer">
          <TableRow>
            <TableCell>Total</TableCell>
            <TableCell>$42</TableCell>
          </TableRow>
        </TableFooter>
      </Table>,
    );

    expect(container.querySelector('[data-slot="table-container"]')).toHaveClass('overflow-x-auto');
    expect(screen.getByRole('table')).toHaveAttribute('data-slot', 'table');
    expect(screen.getByRole('table')).toHaveClass('custom-table');
    expect(screen.getByText('Monthly spend')).toHaveAttribute('data-slot', 'table-caption');
    expect(screen.getByText('Monthly spend')).toHaveClass('custom-caption');
    expect(container.querySelector('[data-slot="table-header"]')).toHaveClass('custom-header');
    expect(container.querySelector('[data-slot="table-body"]')).toHaveClass('custom-body');
    expect(container.querySelector('[data-slot="table-footer"]')).toHaveClass('custom-footer');
    expect(screen.getByRole('columnheader', { name: 'Name' })).toHaveAttribute('scope', 'col');
    expect(screen.getByRole('rowheader', { name: 'Amount' })).toHaveAttribute('scope', 'row');
    expect(screen.getByRole('cell', { name: 'Infrastructure' })).toHaveClass('custom-cell');
    expect(container.querySelector('[data-state="selected"]')).toHaveAttribute('data-slot', 'table-row');

    await user.click(screen.getByRole('button', { name: 'Infrastructure' }));
    expect(onClick).toHaveBeenCalledOnce();
  });
});
