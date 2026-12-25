/**
 * Generate a unique, unguessable ID.
 *
 * IDs are produced with the Web Crypto API so they are never predictable.
 * `crypto.randomUUID` is preferred but requires a secure context in some
 * browsers, so on plain HTTP we fall back to `crypto.getRandomValues` — which
 * is available in both secure and non-secure contexts — rather than the
 * insecure `Math.random`.
 */
export function generateId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    const bytes = new Uint8Array(16);
    crypto.getRandomValues(bytes);
    return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
  }
  throw new Error('secure random number generation is unavailable');
}
