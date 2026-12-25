import { afterEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupAction,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInput,
  SidebarInset,
  SidebarMenu,
  SidebarMenuAction,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarMenuSub,
  SidebarMenuSubButton,
  SidebarMenuSubItem,
  SidebarProvider,
  SidebarRail,
  SidebarSeparator,
  SidebarTrigger,
  useSidebar,
} from './sidebar';

const mobileState = vi.hoisted(() => ({ value: false }));

vi.mock('./use-mobile', () => ({
  useIsMobile: () => mobileState.value,
}));

describe('sidebar', () => {
  afterEach(() => {
    mobileState.value = false;
    document.cookie = 'sidebar_state=; path=/; max-age=0';
  });

  it('throws when sidebar context consumers render outside SidebarProvider', () => {
    function BadConsumer() {
      useSidebar();
      return null;
    }

    expect(() => render(<BadConsumer />)).toThrow('useSidebar must be used within a SidebarProvider.');
    expect(() => render(<SidebarTrigger />)).toThrow('useSidebar must be used within a SidebarProvider.');
  });

  it('toggles desktop state with the trigger, rail, and keyboard shortcut while persisting a cookie', async () => {
    const user = userEvent.setup();
    const triggerClick = vi.fn();
    const { container } = render(
      <SidebarProvider defaultOpen>
        <Sidebar data-testid="sidebar">
          <SidebarHeader>Header</SidebarHeader>
          <SidebarRail />
        </Sidebar>
        <SidebarTrigger onClick={triggerClick} />
      </SidebarProvider>,
    );

    const sidebar = container.querySelector('[data-slot="sidebar"]');
    expect(sidebar).toHaveAttribute('data-state', 'expanded');

    const trigger = container.querySelector<HTMLButtonElement>('[data-sidebar="trigger"]');
    expect(trigger).not.toBeNull();
    await user.click(trigger!);
    expect(triggerClick).toHaveBeenCalledTimes(1);
    expect(sidebar).toHaveAttribute('data-state', 'collapsed');
    expect(document.cookie).toContain('sidebar_state=false');

    fireEvent.keyDown(window, { key: 'b', ctrlKey: true });
    expect(sidebar).toHaveAttribute('data-state', 'expanded');
    expect(document.cookie).toContain('sidebar_state=true');

    await user.click(screen.getByTitle('Toggle Sidebar'));
    expect(sidebar).toHaveAttribute('data-state', 'collapsed');
  });

  it('renders the Sheet-based mobile sidebar when mobile and opened by the trigger', async () => {
    mobileState.value = true;
    const user = userEvent.setup();
    render(
      <SidebarProvider>
        <Sidebar side="right">
          <SidebarContent>Mobile nav</SidebarContent>
        </Sidebar>
        <SidebarTrigger />
      </SidebarProvider>,
    );

    await user.click(screen.getByRole('button', { name: 'Toggle Sidebar' }));
    expect(await screen.findByText('Mobile nav')).toBeInTheDocument();
    expect(screen.getByText('Displays the mobile sidebar.')).toBeInTheDocument();
    expect(document.querySelector('[data-mobile="true"]')).toHaveAttribute('data-slot', 'sidebar');
  });

  it('renders non-collapsible, inset, input, separator, group, menu, and sub-menu parts', () => {
    const { container } = render(
      <SidebarProvider>
        <Sidebar collapsible="none" className="plain-sidebar">
          <SidebarHeader>Top</SidebarHeader>
          <SidebarInput aria-label="Filter" />
          <SidebarSeparator />
          <SidebarContent>
            <SidebarGroup>
              <SidebarGroupLabel asChild><a href="#group">Group label</a></SidebarGroupLabel>
              <SidebarGroupAction aria-label="Add group">+</SidebarGroupAction>
              <SidebarGroupContent>
                <SidebarMenu>
                  <SidebarMenuItem>
                    <SidebarMenuButton isActive variant="outline" size="lg">Primary</SidebarMenuButton>
                    <SidebarMenuAction showOnHover aria-label="More">…</SidebarMenuAction>
                    <SidebarMenuBadge>3</SidebarMenuBadge>
                    <SidebarMenuSub>
                      <SidebarMenuSubItem>
                        <SidebarMenuSubButton href="#child" isActive size="sm">Child</SidebarMenuSubButton>
                      </SidebarMenuSubItem>
                    </SidebarMenuSub>
                  </SidebarMenuItem>
                </SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          </SidebarContent>
          <SidebarFooter>Bottom</SidebarFooter>
        </Sidebar>
        <SidebarInset>Inset content</SidebarInset>
      </SidebarProvider>,
    );

    expect(container.querySelector('[data-slot="sidebar"]')).toHaveClass('plain-sidebar');
    expect(screen.getByLabelText('Filter')).toHaveAttribute('data-sidebar', 'input');
    expect(screen.getByRole('link', { name: 'Group label' })).toHaveAttribute('data-sidebar', 'group-label');
    expect(screen.getByRole('button', { name: 'Primary' })).toHaveAttribute('data-active', 'true');
    expect(screen.getByRole('button', { name: 'Primary' })).toHaveAttribute('data-size', 'lg');
    expect(screen.getByText('3')).toHaveAttribute('data-sidebar', 'menu-badge');
    expect(screen.getByRole('link', { name: 'Child' })).toHaveAttribute('data-active', 'true');
    expect(screen.getByText('Inset content')).toHaveAttribute('data-slot', 'sidebar-inset');
  });

  it('shows menu button tooltip only for collapsed desktop state and supports asChild buttons', async () => {
    const user = userEvent.setup();
    render(
      <SidebarProvider defaultOpen={false}>
        <Sidebar collapsible="icon">
          <SidebarContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton tooltip={{ children: 'Settings tip', side: 'right' }} asChild>
                  <a href="#settings"><span>Settings</span></a>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
          </SidebarContent>
        </Sidebar>
      </SidebarProvider>,
    );

    const settings = screen.getByRole('link', { name: 'Settings' });
    expect(settings).toHaveAttribute('data-sidebar', 'menu-button');
    await user.hover(settings);
    expect(await screen.findAllByText('Settings tip')).not.toHaveLength(0);
  });
});
