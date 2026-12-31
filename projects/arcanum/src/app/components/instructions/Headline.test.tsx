import { describe, expect, it } from 'vitest';
import { render, screen } from '@testing-library/react';
import { Headline } from './Headline';

describe('Headline', () => {
  it('names the weight budget in its title', () => {
    render(<Headline tokens="9,100" tool="claude" budget={12000} />);
    expect(screen.getByTitle('Weight budget: 12,000 tokens')).toHaveTextContent('9,100');
  });

  it('has no title without a budget', () => {
    render(<Headline tokens="–" tool="claude" />);
    expect(screen.getByText('–').closest('p')).not.toHaveAttribute('title');
  });
});
