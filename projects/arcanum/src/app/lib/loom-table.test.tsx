import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@loom/ui/table';

// Guards the accessibility fix for SonarQube typescript:S5256: data tables must
// expose a valid header row whose cells are scoped, so assistive technology can
// associate each column with its data cells.
describe('@loom/ui/table header accessibility', () => {
  it('renders TableHead as a column-scoped header cell by default', () => {
    render(
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Package</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell>arcanum</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );

    const header = screen.getByRole('columnheader', { name: 'Package' });
    expect(header.tagName).toBe('TH');
    expect(header).toHaveAttribute('scope', 'col');
  });

  it('allows the scope to be overridden for row headers', () => {
    render(
      <Table>
        <TableBody>
          <TableRow>
            <TableHead scope="row">arcanum</TableHead>
            <TableCell>0.38.3</TableCell>
          </TableRow>
        </TableBody>
      </Table>,
    );

    const rowHeader = screen.getByRole('rowheader', { name: 'arcanum' });
    expect(rowHeader).toHaveAttribute('scope', 'row');
  });
});
