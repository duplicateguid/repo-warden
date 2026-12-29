export function rand(min: number, max: number) {
  return Math.random() * (max - min) + min;
}
export function pick<T>(arr: T[]): T {
  if (arr.length === 0) {
    throw new Error('pick() requires a non-empty array');
  }
  return arr[Math.floor(Math.random() * arr.length)];
}

export function dist(a: { x: number; y: number }, b: { x: number; y: number }) {
  return Math.hypot(a.x - b.x, a.y - b.y);
}

// distSq returns the squared distance between two points. It avoids the sqrt in
// dist(), so it is used as a cheap early-reject in the O(n^2)-per-frame
// connection loops: only pairs whose squared distance is under the (squared)
// threshold pay for the full dist() call.
export function distSq(a: { x: number; y: number }, b: { x: number; y: number }) {
  const dx = a.x - b.x;
  const dy = a.y - b.y;
  return dx * dx + dy * dy;
}

export interface Point {
  x: number;
  y: number;
}

export function wrappedCoordinate(value: number, size: number, margin: number): number {
  if (value < -margin) return size + margin;
  if (value > size + margin) return -margin;
  return value;
}

export function limitedTrail(trail: Point[], point: Point, maxLength: number): Point[] {
  const next = [...trail, point];
  if (next.length <= maxLength) return next;
  return next.slice(next.length - maxLength);
}
