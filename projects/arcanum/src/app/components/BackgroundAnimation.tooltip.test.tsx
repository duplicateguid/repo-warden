import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { canvasContextMock } from './background/canvasFixture';
import { pluginGlyphFixture } from './background/sceneFixture';
import type { PluginGlyph } from './background/types';
import { BackgroundAnimation } from './BackgroundAnimation';

const running = vi.hoisted(() => ({ glyphs: [] as unknown[], stop: vi.fn() }));
vi.mock('./background/engine', () => ({
  startAnimation: () => ({ pluginGlyphs: () => running.glyphs, stop: running.stop }),
}));

const showGlyphs = (...glyphs: PluginGlyph[]) => { running.glyphs = glyphs; };

describe('BackgroundAnimation tooltip', () => {
  beforeEach(() => {
    running.stop.mockClear();
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(canvasContextMock());
  });
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it('names the plugin under the pointer and hides again when it leaves', () => {
    showGlyphs(pluginGlyphFixture({ x: 200, y: 100 }));
    render(<BackgroundAnimation />);

    fireEvent.mouseMove(document, { clientX: 210, clientY: 110 });
    expect(screen.getByText('Docs')).toBeInTheDocument();
    expect(screen.getByText('Rune')).toBeInTheDocument();
    expect(screen.getByText('Documentation helper')).toBeInTheDocument();

    fireEvent.mouseMove(document, { clientX: 400, clientY: 400 });
    expect(screen.queryByText('Docs')).toBeNull();
  });

  it.each([
    { name: 'there are no plugin glyphs', glyphs: [] },
    { name: 'the glyph has faded out', glyphs: [pluginGlyphFixture({ x: 200, y: 100, opacity: 0.01 })] },
  ])('shows nothing when $name', ({ glyphs }) => {
    showGlyphs(...glyphs);
    render(<BackgroundAnimation />);
    fireEvent.mouseMove(document, { clientX: 200, clientY: 100 });
    expect(screen.queryByText('Docs')).toBeNull();
  });

  it('stops the animation when it unmounts', () => {
    const { unmount } = render(<BackgroundAnimation />);
    unmount();
    expect(running.stop).toHaveBeenCalledTimes(1);
  });
});
