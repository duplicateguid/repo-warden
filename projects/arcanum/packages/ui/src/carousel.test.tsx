import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { Carousel, CarouselContent, CarouselItem, CarouselNext, CarouselPrevious } from './carousel';

const emblaState = vi.hoisted(() => ({
  ref: vi.fn(),
  api: undefined as
    | undefined
    | {
        scrollPrev: ReturnType<typeof vi.fn>;
        scrollNext: ReturnType<typeof vi.fn>;
        canScrollPrev: ReturnType<typeof vi.fn>;
        canScrollNext: ReturnType<typeof vi.fn>;
        on: ReturnType<typeof vi.fn>;
        off: ReturnType<typeof vi.fn>;
      },
}));

vi.mock('embla-carousel-react', () => ({
  default: vi.fn(() => [emblaState.ref, emblaState.api]),
}));

describe('Carousel', () => {
  beforeEach(() => {
    emblaState.ref = vi.fn();
    emblaState.api = {
      scrollPrev: vi.fn(),
      scrollNext: vi.fn(),
      canScrollPrev: vi.fn(() => true),
      canScrollNext: vi.fn(() => true),
      on: vi.fn(),
      off: vi.fn(),
    };
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  it('throws when carousel parts render outside a Carousel', () => {
    expect(() => render(<CarouselContent />)).toThrow('useCarousel must be used within a <Carousel />');
  });

  it('renders slides and controls, exposes the api, and scrolls by click and keyboard', async () => {
    const user = userEvent.setup();
    const setApi = vi.fn();
    render(
      <Carousel setApi={setApi} opts={{ loop: true }}>
        <CarouselContent>
          <CarouselItem>First slide</CarouselItem>
          <CarouselItem>Second slide</CarouselItem>
        </CarouselContent>
        <CarouselPrevious />
        <CarouselNext />
      </Carousel>,
    );

    expect(screen.getByRole('region', { name: '' })).toHaveAttribute('aria-roledescription', 'carousel');
    expect(screen.getAllByRole('group')).toHaveLength(2);
    await waitFor(() => expect(setApi).toHaveBeenCalledWith(emblaState.api));

    await user.click(screen.getByRole('button', { name: 'Next slide' }));
    expect(emblaState.api?.scrollNext).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(screen.getByRole('region'), { key: 'ArrowLeft' });
    expect(emblaState.api?.scrollPrev).toHaveBeenCalledTimes(1);
    fireEvent.keyDown(screen.getByRole('region'), { key: 'ArrowRight' });
    expect(emblaState.api?.scrollNext).toHaveBeenCalledTimes(2);
  });

  it('renders vertical orientation classes and disabled controls when scrolling is unavailable', async () => {
    emblaState.api!.canScrollPrev.mockReturnValue(false);
    emblaState.api!.canScrollNext.mockReturnValue(false);
    render(
      <Carousel orientation="vertical">
        <CarouselContent data-testid="content"><CarouselItem>Only slide</CarouselItem></CarouselContent>
        <CarouselPrevious />
        <CarouselNext />
      </Carousel>,
    );

    await waitFor(() => expect(screen.getByRole('button', { name: 'Previous slide' })).toBeDisabled());
    expect(screen.getByRole('button', { name: 'Next slide' })).toBeDisabled();
    expect(screen.getByTestId('content')).toHaveClass('-mt-4', 'flex-col');
  });
});
