import { describe, expect, it, vi } from 'vitest';
import { useState } from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Checkbox } from './Checkbox';

describe('Checkbox', () => {
  it('renders an accessible checkbox reflecting the checked prop', () => {
    render(<Checkbox checked aria-label="Accept" onChange={() => {}} />);
    const box = screen.getByRole('checkbox', { name: 'Accept' });
    expect(box).toBeChecked();
  });

  it('shows the check indicator only when checked', () => {
    const { rerender, container } = render(<Checkbox checked={false} aria-label="x" onChange={() => {}} />);
    expect(container.querySelector('svg')).toBeNull();
    rerender(<Checkbox checked aria-label="x" onChange={() => {}} />);
    expect(container.querySelector('svg')).not.toBeNull();
  });

  it('fires onChange when toggled', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Checkbox checked={false} aria-label="Toggle" onChange={onChange} />);
    await user.click(screen.getByRole('checkbox', { name: 'Toggle' }));
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it('supports controlled toggling end to end', async () => {
    const user = userEvent.setup();
    function Host() {
      const [on, setOn] = useState(false);
      return <Checkbox checked={on} aria-label="State" onChange={(e) => setOn(e.target.checked)} />;
    }
    render(<Host />);
    const box = screen.getByRole('checkbox', { name: 'State' });
    expect(box).not.toBeChecked();
    await user.click(box);
    expect(box).toBeChecked();
  });

  it('applies layout classes to the wrapper', () => {
    const { container } = render(
      <Checkbox checked={false} aria-label="y" onChange={() => {}} className="pointer-events-none mt-1" />,
    );
    const wrapper = container.firstChild as HTMLElement;
    expect(wrapper.className).toContain('pointer-events-none');
    expect(wrapper.className).toContain('mt-1');
  });
});
