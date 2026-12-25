import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

vi.mock('@radix-ui/react-scroll-area', () => ({
  Root: ({ children, ...props }: any) => <div {...props}>{children}</div>,
  Viewport: ({ children, ...props }: any) => <div {...props}>{children}</div>,
  ScrollAreaScrollbar: ({ children, orientation, ...props }: any) => (
    <div data-orientation={orientation} {...props}>{children}</div>
  ),
  ScrollAreaThumb: (props: any) => <div {...props} />,
  Corner: (props: any) => <div data-slot="scroll-area-corner" {...props} />,
}));

import { ScrollArea, ScrollBar } from './scroll-area';

describe('ScrollArea', () => {
  it('renders content with the default vertical scrollbar and an explicit horizontal scrollbar', async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    const { container } = render(
      <ScrollArea className="custom-scroll-area" style={{ height: 120, width: 120 }}>
        <button type="button" onClick={onClick}>Scrollable action</button>
        <div style={{ height: 400, width: 400 }}>Tall and wide content</div>
        <ScrollBar orientation="horizontal" className="custom-horizontal" />
      </ScrollArea>,
    );

    expect(container.querySelector('[data-slot="scroll-area"]')).toHaveClass('relative', 'custom-scroll-area');
    expect(container.querySelector('[data-slot="scroll-area-viewport"]')).toBeInTheDocument();
    expect(screen.getByText('Tall and wide content')).toBeInTheDocument();
    const scrollbars = container.querySelectorAll('[data-slot="scroll-area-scrollbar"]');
    expect(scrollbars).toHaveLength(2);
    expect(scrollbars[0]).toHaveAttribute('data-orientation', 'horizontal');
    expect(scrollbars[0]).toHaveClass('h-2.5', 'flex-col', 'custom-horizontal');
    expect(scrollbars[1]).toHaveAttribute('data-orientation', 'vertical');
    expect(scrollbars[1]).toHaveClass('h-full', 'w-2.5');
    expect(container.querySelectorAll('[data-slot="scroll-area-thumb"]')).toHaveLength(2);

    await user.click(screen.getByRole('button', { name: /scrollable action/i }));
    expect(onClick).toHaveBeenCalledOnce();
  });
});

describe('ScrollArea viewport content wrapper', () => {
  it('overrides the inline display:table Radix puts on the content wrapper', () => {
    render(
      <ScrollArea>
        <div>content</div>
      </ScrollArea>,
    );
    const viewport = document.querySelector('[data-slot=scroll-area-viewport]');
    expect(viewport).not.toBeNull();
    // `display: table` is written inline by Radix, so only the important
    // modifier can beat it. Losing the `!` silently reinstates the bug.
    expect(viewport?.className).toContain('[&>div]:block!');
  });

  it('applies the override to every ScrollArea, not just opted-in ones', () => {
    const { container } = render(
      <ScrollArea className="h-40">
        <p className="truncate">a very long line that would otherwise widen the table box</p>
      </ScrollArea>,
    );
    const viewports = container.querySelectorAll('[data-slot=scroll-area-viewport]');
    expect(viewports.length).toBeGreaterThan(0);
    for (const v of viewports) expect(v.className).toContain('[&>div]:block!');
  });
});
