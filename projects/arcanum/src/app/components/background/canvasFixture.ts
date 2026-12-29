import { vi } from 'vitest';

/** A 2D context whose drawing calls are recorded instead of painted. */
export function canvasContextMock() {
  const gradient = { addColorStop: vi.fn() };
  return {
    arc: vi.fn(),
    beginPath: vi.fn(),
    clearRect: vi.fn(),
    closePath: vi.fn(),
    createRadialGradient: vi.fn(() => gradient),
    fill: vi.fn(),
    fillRect: vi.fn(),
    lineTo: vi.fn(),
    moveTo: vi.fn(),
    setLineDash: vi.fn(),
    setTransform: vi.fn(),
    stroke: vi.fn(),
    fillStyle: '',
    globalAlpha: 1,
    lineCap: '',
    lineJoin: '',
    lineWidth: 0,
    shadowBlur: 0,
    shadowColor: '',
    strokeStyle: '',
  } as unknown as CanvasRenderingContext2D;
}
