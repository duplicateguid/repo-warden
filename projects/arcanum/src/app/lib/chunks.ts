/**
 * The named vendor chunks of the production build. Only these are grouped by
 * hand: every other dependency is left to the bundler, which puts it with the
 * code that imports it, so a library only a lazy view needs loads with that view.
 */

// React comes first and takes `react/jsx-runtime` with it: a later group that
// captured the runtime would be loaded by every page.
const CHUNKS: ReadonlyArray<readonly [name: string, packages: RegExp]> = [
  ['react', /\/node_modules\/(react|react-dom|scheduler)\//],
  ['icons', /\/node_modules\/lucide-react\//],
  ['xterm', /\/node_modules\/@xterm\//],
];

export function chunkFor(id: string): string | undefined {
  const normalized = id.replaceAll('\\', '/');
  return CHUNKS.find(([, packages]) => packages.test(normalized))?.[0];
}
