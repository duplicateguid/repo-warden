import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Tabs, TabsContent, TabsList, TabsTrigger } from './tabs';

describe('Tabs', () => {
  it('switches active content and calls onValueChange', async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    const { container } = render(
      <Tabs defaultValue="overview" onValueChange={onValueChange} className="custom-tabs">
        <TabsList className="custom-list" aria-label="Project sections">
          <TabsTrigger value="overview" className="custom-trigger">Overview</TabsTrigger>
          <TabsTrigger value="settings">Settings</TabsTrigger>
        </TabsList>
        <TabsContent value="overview" forceMount className="custom-content">Overview panel</TabsContent>
        <TabsContent value="settings" forceMount>Settings panel</TabsContent>
      </Tabs>,
    );

    expect(container.querySelector('[data-slot="tabs"]')).toHaveClass('flex', 'custom-tabs');
    expect(screen.getByRole('tablist', { name: /project sections/i })).toHaveAttribute('data-slot', 'tabs-list');
    expect(screen.getByRole('tab', { name: 'Overview' })).toHaveAttribute('data-slot', 'tabs-trigger');
    expect(screen.getByRole('tabpanel', { name: 'Overview' })).toHaveTextContent('Overview panel');
    expect(screen.getByRole('tabpanel', { name: 'Overview' })).toHaveClass('custom-content');
    expect(screen.getByText('Settings panel').closest('[data-slot="tabs-content"]')).toHaveAttribute('data-state', 'inactive');

    await user.click(screen.getByRole('tab', { name: 'Settings' }));

    expect(onValueChange).toHaveBeenCalledWith('settings');
    expect(screen.getByRole('tab', { name: 'Settings' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.getByText('Overview panel').closest('[data-slot="tabs-content"]')).toHaveAttribute('data-state', 'inactive');
    expect(screen.getByRole('tabpanel', { name: 'Settings' })).toHaveAttribute('data-state', 'active');
    expect(screen.getByRole('tabpanel', { name: 'Settings' })).toHaveTextContent('Settings panel');
  });
});
