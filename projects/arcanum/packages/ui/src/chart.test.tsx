import { describe, expect, it, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { ChartContainer, ChartLegendContent, ChartStyle, ChartTooltipContent } from './chart';

vi.mock('recharts', async () => {
  const React = await import('react');
  return {
    ResponsiveContainer: ({ children }: { children: React.ReactNode }) => React.createElement('div', { 'data-testid': 'responsive-container' }, children),
    Tooltip: (props: Record<string, unknown>) => React.createElement('div', { 'data-testid': 'recharts-tooltip', ...props }),
    Legend: (props: Record<string, unknown>) => React.createElement('div', { 'data-testid': 'recharts-legend', ...props }),
  };
});

function StarIcon() {
  return <svg aria-label="star icon" />;
}

const payload = [
  {
    dataKey: 'visitors',
    name: 'visitors',
    value: 12345,
    color: '#123456',
    payload: { fill: '#abcdef', visitors: 'visitors' },
  },
];

describe('chart components', () => {
  it('throws when chart consumers render outside ChartContainer', () => {
    expect(() => render(<ChartTooltipContent active payload={payload as never} />)).toThrow('useChart must be used within a <ChartContainer />');
  });

  it('renders a chart container with data-chart id, responsive child, and injected theme CSS vars', () => {
    const { container } = render(
      <ChartContainer
        id="traffic"
        config={{
          visitors: { label: 'Visitors', color: '#2563eb' },
          revenue: { label: 'Revenue', theme: { light: '#16a34a', dark: '#22c55e' } },
        }}
      >
        <div>Chart body</div>
      </ChartContainer>,
    );

    expect(container.querySelector('[data-chart="chart-traffic"]')).toHaveAttribute('data-slot', 'chart');
    expect(screen.getByTestId('responsive-container')).toHaveTextContent('Chart body');
    const style = container.querySelector('style');
    expect(style?.innerHTML).toContain('--color-visitors: #2563eb;');
    expect(style?.innerHTML).toContain('--color-revenue: #16a34a;');
    expect(style?.innerHTML).toContain('.dark [data-chart=chart-traffic]');
  });

  it('does not render ChartStyle when config has no colors', () => {
    const { container } = render(<ChartStyle id="empty" config={{ plain: { label: 'Plain' } }} />);
    expect(container.querySelector('style')).toBeNull();
  });

  it('formats tooltip labels, indicators, values, custom formatters, and hidden states', () => {
    const formatter = vi.fn((value: unknown, name: unknown) => <span>{String(name)}:{String(value)}</span>);
    const { rerender } = render(
      <ChartContainer config={{ visitors: { label: 'Visitors', icon: StarIcon } }}>
        <ChartTooltipContent active payload={payload as never} label="visitors" indicator="line" />
      </ChartContainer>,
    );

    expect(screen.getAllByText('Visitors')).not.toHaveLength(0);
    expect(screen.getByText('12,345')).toBeInTheDocument();
    expect(screen.getByLabelText('star icon')).toBeInTheDocument();

    rerender(
      <ChartContainer config={{ visitors: { label: 'Visitors' } }}>
        <ChartTooltipContent active payload={payload as never} hideLabel hideIndicator formatter={formatter} />
      </ChartContainer>,
    );
    expect(screen.getByText('visitors:12345')).toBeInTheDocument();
    expect(formatter).toHaveBeenCalledWith(12345, 'visitors', expect.any(Object), 0, payload[0].payload);

    rerender(
      <ChartContainer config={{ visitors: { label: 'Visitors' } }}>
        <ChartTooltipContent active={false} payload={payload as never} />
      </ChartContainer>,
    );
    expect(screen.queryByText('Visitors')).not.toBeInTheDocument();
  });

  it('renders dashed tooltip indicators, label formatters, payload-derived config keys, and legends', () => {
    const { container } = render(
      <ChartContainer
        config={{
          mapped: { label: 'Mapped label' },
          visitors: { label: 'Visitors', icon: StarIcon },
        }}
      >
        <ChartTooltipContent
          active
          payload={[{ ...payload[0], name: 'mapped', dataKey: 'series' }] as never}
          labelKey="visitors"
          indicator="dashed"
          labelFormatter={(value) => `Label: ${String(value)}`}
        />
        <ChartLegendContent
          verticalAlign="top"
          payload={[{ value: 'Visitors legend', dataKey: 'visitors', color: '#123456', payload: {} }] as never}
        />
        <ChartLegendContent
          hideIcon
          payload={[{ value: 'Mapped legend', dataKey: 'mapped', color: '#654321', payload: {} }] as never}
        />
      </ChartContainer>,
    );

    expect(screen.getByText('Label: Visitors')).toBeInTheDocument();
    expect(screen.getAllByText('Mapped label')).not.toHaveLength(0);
    expect(screen.getByText('Visitors')).toBeInTheDocument();
    expect(screen.getAllByLabelText('star icon')).toHaveLength(1);
    const mappedLegend = screen.getAllByText('Mapped label').at(-1);
    expect(mappedLegend).toBeDefined();
    expect(Array.from(container.querySelectorAll<HTMLElement>('[style]')).some((element) => element.style.backgroundColor === 'rgb(101, 67, 33)' || element.style.backgroundColor === '#654321')).toBe(true);
  });
});
