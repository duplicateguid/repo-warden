// @vitest-environment node
import { existsSync } from 'node:fs';
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import { brotliDecompressSync, gunzipSync } from 'node:zlib';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';

import { MIN_COMPRESS_BYTES, compressFile, precompress } from './precompress';

const LARGE = 'export const x = 1;\n'.repeat(200);
const SMALL = 'x'.repeat(MIN_COMPRESS_BYTES - 1);

let dir: string;

beforeEach(async () => {
  dir = await mkdtemp(path.join(os.tmpdir(), 'precompress-'));
  await mkdir(path.join(dir, 'assets'));
});

afterEach(async () => {
  await rm(dir, { recursive: true, force: true });
});

async function write(fileName: string, content: string): Promise<string> {
  const file = path.join(dir, fileName);
  await writeFile(file, content);
  return file;
}

describe('compressFile', () => {
  it('writes brotli and gzip copies that decompress to the original', async () => {
    const file = await write('assets/a-12345678.js', LARGE);
    await compressFile(dir, 'assets/a-12345678.js');

    expect(brotliDecompressSync(await readFile(`${file}.br`)).toString()).toBe(LARGE);
    expect(gunzipSync(await readFile(`${file}.gz`)).toString()).toBe(LARGE);
  });

  it.each([
    ['index.html', LARGE],
    ['assets/font-12345678.woff2', LARGE],
    ['assets/tiny-12345678.js', SMALL],
  ])('leaves %s alone', async (fileName, content) => {
    const file = await write(fileName, content);
    await compressFile(dir, fileName);

    expect(existsSync(`${file}.br`)).toBe(false);
    expect(existsSync(`${file}.gz`)).toBe(false);
  });
});

describe('precompress', () => {
  type WriteBundle = (options: { dir?: string }, bundle: Record<string, unknown>) => Promise<void>;
  const writeBundle = precompress().writeBundle as unknown as WriteBundle;

  it('compresses every file of the bundle', async () => {
    const file = await write('assets/a-12345678.css', LARGE);
    await writeBundle({ dir }, { 'assets/a-12345678.css': {} });

    expect(existsSync(`${file}.br`)).toBe(true);
  });

  it('does nothing without an output directory', async () => {
    await expect(writeBundle({}, { 'assets/missing.js': {} })).resolves.toBeUndefined();
  });
});
