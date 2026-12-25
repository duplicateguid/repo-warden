import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';

// Mock the v4 surface the components actually import (Group / Panel /
// Separator). The previous mock invented PanelGroup / PanelResizeHandle, which
// this package has not exported since v3 — so the suite agreed with the mock
// while the component was broken against the installed library.
vi.mock('react-resizable-panels', () => ({
  Group: ({ children, orientation, ...props }: any) => <div {...props}>{children}</div>,
  Panel: ({ children, defaultSize, minSize, ...props }: any) => <div {...props}>{children}</div>,
  Separator: ({ children, ...props }: any) => <div {...props}>{children}</div>,
}));

import { ResizableHandle, ResizablePanel, ResizablePanelGroup } from './resizable';

describe('Resizable', () => {
  it('renders panel group, panels, and handles with and without visible grip', async () => {
    const user = userEvent.setup();
    const onClick = vi.fn();
    const { container } = render(
      <ResizablePanelGroup orientation="horizontal" className="custom-group">
        <ResizablePanel defaultSize={50} minSize={20}>
          <button type="button" onClick={onClick}>Left panel</button>
        </ResizablePanel>
        <ResizableHandle withHandle className="custom-handle" />
        <ResizablePanel defaultSize={50} minSize={20}>Right panel</ResizablePanel>
        <ResizableHandle />
        <ResizablePanel defaultSize={0} minSize={0}>Collapsed panel</ResizablePanel>
      </ResizablePanelGroup>,
    );

    expect(container.querySelector('[data-slot="resizable-panel-group"]')).toHaveClass('flex', 'custom-group');
    expect(container.querySelectorAll('[data-slot="resizable-panel"]')).toHaveLength(3);
    expect(screen.getByText('Right panel')).toHaveAttribute('data-slot', 'resizable-panel');
    const handles = container.querySelectorAll('[data-slot="resizable-handle"]');
    expect(handles).toHaveLength(2);
    expect(handles[0]).toHaveClass('custom-handle');
    expect(handles[0].querySelector('svg')).toBeInTheDocument();
    expect(handles[1].querySelector('svg')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /left panel/i }));
    expect(onClick).toHaveBeenCalledOnce();
  });

  it('publishes the group orientation for the orientation-dependent styles', () => {
    const { container } = render(
      <ResizablePanelGroup orientation="vertical">
        <ResizablePanel defaultSize={50}>Top</ResizablePanel>
        <ResizableHandle withHandle />
        <ResizablePanel defaultSize={50}>Bottom</ResizablePanel>
      </ResizablePanelGroup>,
    );

    // v4 emits no direction attribute, so the group publishes it and the handle
    // keys off it as an ancestor - assert the handle really is a descendant.
    const group = container.querySelector('[data-slot="resizable-panel-group"]');
    expect(group).toHaveAttribute('data-panel-group-direction', 'vertical');
    expect(group?.querySelector('[data-slot="resizable-handle"]')).toBeInTheDocument();
  });
});
