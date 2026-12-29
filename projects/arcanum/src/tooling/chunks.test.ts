// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { chunkFor } from './chunks';

const STORE = '/repo/node_modules/.pnpm/pkg@1.0.0/node_modules';

describe('chunkFor', () => {
  it.each([
    [`${STORE}/react/index.js`, 'react'],
    [`${STORE}/react/jsx-runtime.js`, 'react'],
    [`${STORE}/react-dom/client.js`, 'react'],
    [`${STORE}/scheduler/index.js`, 'react'],
    ['C:\\repo\\node_modules\\react\\index.js', 'react'],
    [`${STORE}/lucide-react/dist/esm/icons/copy.js`, 'icons'],
    [`${STORE}/@xterm/xterm/lib/xterm.js`, 'xterm'],
    [`${STORE}/react-markdown/index.js`, undefined],
    [`${STORE}/react-router/dist/index.js`, undefined],
    [`${STORE}/unified/index.js`, undefined],
    ['/repo/src/app/App.tsx', undefined],
  ])('puts %s in %s', (id, chunk) => {
    expect(chunkFor(id)).toBe(chunk);
  });
});
