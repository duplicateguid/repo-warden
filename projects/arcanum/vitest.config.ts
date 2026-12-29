import { defineConfig } from 'vitest/config';
import os from 'node:os';
import path from 'node:path';
import react from '@vitejs/plugin-react';

import { detectCpuLimit, describeWorkerPool, parseWorkerOverride, resolveWorkerCap } from './src/tooling/cpuQuota';

// In a Kubernetes pod vitest would size its pool from the node's cores, not the
// pod's CPU quota, and correct tests would exceed their time limits. The pool is
// therefore capped at `VITEST_MAX_WORKERS` or else the cgroup quota; with neither,
// as on a developer machine, this changes nothing. See src/tooling/cpuQuota.ts.
//
// `os.availableParallelism()` rather than `os.cpus().length`, because on Linux it
// honours the CPU-affinity mask of the process.
const cpuLimit = detectCpuLimit();
const hostCpus = os.availableParallelism();
const workerOverride = parseWorkerOverride(process.env.VITEST_MAX_WORKERS);
const maxWorkers = resolveWorkerCap(workerOverride, cpuLimit, hostCpus);

// Always printed, capped or not: an uncapped pool in CI means that
// `VITEST_MAX_WORKERS` was not forwarded into the golem build container.
console.info(`[vitest] ${describeWorkerPool(maxWorkers, workerOverride, cpuLimit, hostCpus)}`);

export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: ['./vitest.setup.ts'],
    ...(maxWorkers === null ? {} : { maxWorkers, minWorkers: 1 }),
    // Suppress React's noisy "not wrapped in act(...)" warnings, which are test
    // infrastructure noise rather than actionable failures. Everything else
    // (real console errors/warnings, per-file results) is left untouched.
    onConsoleLog(log) {
      if (log.includes('act(...)') && log.includes('wrapped')) {
        return false;
      }
    },
    include: [
      'src/**/*.{test,spec}.{ts,tsx}',
      'packages/*/src/**/*.{test,spec}.{ts,tsx}',
    ],
    css: false,
    coverage: {
      provider: 'v8',
      // Emit lcov in addition to a human-readable text summary. `task
      // build-arcanum` copies coverage/lcov.info into the artifacts tree.
      reporter: ['text', 'lcov'],
      // Report coverage across all analysed frontend sources, including the app
      // shell and workspace packages, so the figure reflects the whole
      // TS/React tree.
      include: ['src/**/*.{ts,tsx}', 'packages/*/src/**/*.{ts,tsx}'],
      exclude: [
        'src/**/*.{test,spec}.{ts,tsx}',
        'src/**/*.d.ts',
        'packages/*/src/**/*.{test,spec}.{ts,tsx}',
        'packages/*/src/**/*.d.ts',
      ],
    },
  },
});
