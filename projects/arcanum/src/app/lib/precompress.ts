import { readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { promisify } from 'node:util';
import { brotliCompress, constants, gzip } from 'node:zlib';
import type { Plugin } from 'vite';

const brotli = promisify(brotliCompress);
const gzipAsync = promisify(gzip);

// Only the hashed files are served from disk as they are: index.html gets the
// auth token written into it on every request. Fonts and images are already
// compressed.
const COMPRESSIBLE = /^assets\/.*\.(js|css|svg|json)$/;

/** A smaller file fits in one packet either way. */
export const MIN_COMPRESS_BYTES = 1024;

/** The encodings the Go server looks for, by the suffix it adds to a file name. */
const ENCODERS: ReadonlyArray<readonly [suffix: string, encode: (data: Buffer) => Promise<Buffer>]> = [
  ['.br', (data) => brotli(data, { params: { [constants.BROTLI_PARAM_QUALITY]: constants.BROTLI_MAX_QUALITY } })],
  ['.gz', (data) => gzipAsync(data, { level: constants.Z_BEST_COMPRESSION })],
];

/** Writes `<file>.br` and `<file>.gz` next to a compressible build output. */
export async function compressFile(outDir: string, fileName: string): Promise<void> {
  if (!COMPRESSIBLE.test(fileName)) return;
  const source = path.join(outDir, fileName);
  const data = await readFile(source);
  if (data.length < MIN_COMPRESS_BYTES) return;
  await Promise.all(ENCODERS.map(async ([suffix, encode]) => writeFile(source + suffix, await encode(data))));
}

/** Compresses the hashed assets once the build has written them. */
export function precompress(): Plugin {
  return {
    name: 'arcanum-precompress',
    apply: 'build',
    async writeBundle(options, bundle) {
      const outDir = options.dir;
      if (!outDir) return;
      await Promise.all(Object.keys(bundle).map((fileName) => compressFile(outDir, fileName)));
    },
  };
}
