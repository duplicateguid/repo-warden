import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from './accordion';

describe('Accordion', () => {
  it('expands a single item when its trigger is clicked', async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    const { container } = render(
      <Accordion type="single" collapsible onValueChange={onValueChange} className="custom-accordion">
        <AccordionItem value="item-1" className="custom-item">
          <AccordionTrigger className="custom-trigger">Details</AccordionTrigger>
          <AccordionContent className="custom-content">Single content</AccordionContent>
        </AccordionItem>
      </Accordion>,
    );

    const trigger = screen.getByRole('button', { name: /details/i });
    expect(container.querySelector('[data-slot="accordion"]')).toHaveClass('custom-accordion');
    expect(container.querySelector('[data-slot="accordion-item"]')).toHaveClass('border-b', 'custom-item');
    expect(trigger).toHaveAttribute('data-slot', 'accordion-trigger');
    expect(trigger).toHaveAttribute('aria-expanded', 'false');

    await user.click(trigger);

    expect(trigger).toHaveAttribute('aria-expanded', 'true');
    expect(await screen.findByText('Single content')).toBeVisible();
    expect(screen.getByText('Single content').parentElement).toHaveAttribute('data-slot', 'accordion-content');
    expect(screen.getByText('Single content')).toHaveClass('custom-content');
    expect(onValueChange).toHaveBeenCalledWith('item-1');
  });

  it('supports multiple expanded items', async () => {
    const user = userEvent.setup();
    render(
      <Accordion type="multiple">
        <AccordionItem value="alpha">
          <AccordionTrigger>Alpha</AccordionTrigger>
          <AccordionContent>Alpha content</AccordionContent>
        </AccordionItem>
        <AccordionItem value="beta">
          <AccordionTrigger>Beta</AccordionTrigger>
          <AccordionContent>Beta content</AccordionContent>
        </AccordionItem>
      </Accordion>,
    );

    await user.click(screen.getByRole('button', { name: /alpha/i }));
    await user.click(screen.getByRole('button', { name: /beta/i }));

    expect(screen.getByRole('button', { name: /alpha/i })).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByRole('button', { name: /beta/i })).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByText('Alpha content')).toBeVisible();
    expect(screen.getByText('Beta content')).toBeVisible();
  });
});
