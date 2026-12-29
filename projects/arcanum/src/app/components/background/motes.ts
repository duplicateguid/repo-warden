import { dist, type Point } from './math';

export interface MoteForce {
  ax: number;
  ay: number;
}

export function moteAttraction(mote: Point, target: { x: number; y: number; opacity: number }, range: number, strength: number): MoteForce {
  const d = dist(mote, target);
  if (d <= 0 || d >= range || target.opacity <= 0.03) return { ax: 0, ay: 0 };
  const pull = strength * (1 - d / range);
  return {
    ax: ((target.x - mote.x) / d) * pull,
    ay: ((target.y - mote.y) / d) * pull,
  };
}
