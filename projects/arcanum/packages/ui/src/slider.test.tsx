import { useState } from 'react';
import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Slider } from './slider';

describe('Slider', () => {
  it('renders default range thumbs when no value is provided', () => {
    const { container } = render(<Slider aria-label="Range" className="max-w-sm" />);

    const root = container.querySelector('[data-slot="slider"]');
    expect(root).toHaveClass('relative', 'max-w-sm');
    expect(container.querySelector('[data-slot="slider-track"]')).toBeInTheDocument();
    expect(container.querySelector('[data-slot="slider-range"]')).toBeInTheDocument();
    expect(container.querySelectorAll('[data-slot="slider-thumb"]')).toHaveLength(2);
  });

  it('renders uncontrolled thumbs from defaultValue and responds to keyboard changes', async () => {
    const user = userEvent.setup();
    const onValueChange = vi.fn();
    const { container } = render(<Slider defaultValue={[25]} min={0} max={50} step={5} onValueChange={onValueChange} />);

    const slider = screen.getByRole('slider');
    expect(container.querySelectorAll('[data-slot="slider-thumb"]')).toHaveLength(1);
    expect(slider).toHaveAttribute('aria-valuenow', '25');

    slider.focus();
    await user.keyboard('{ArrowRight}');

    expect(onValueChange).toHaveBeenCalled();
    expect(slider).toHaveAttribute('aria-valuenow', '30');
  });

  it('supports controlled value updates', async () => {
    const user = userEvent.setup();
    function Host() {
      const [value, setValue] = useState([10]);
      return <Slider value={value} min={0} max={20} step={5} onValueChange={setValue} />;
    }

    render(<Host />);
    const slider = screen.getByRole('slider');
    slider.focus();
    await user.keyboard('{ArrowRight}');

    expect(slider).toHaveAttribute('aria-valuenow', '15');
  });

  it('applies disabled state classes and props', () => {
    const { container } = render(<Slider disabled value={[40]} />);

    const root = container.querySelector('[data-slot="slider"]');
    expect(root).toHaveAttribute('data-disabled');
    expect(root).toHaveClass('data-[disabled]:opacity-50');
    expect(screen.getByRole('slider')).toHaveAttribute('aria-valuenow', '40');
  });
});
