import type { ScanStatus } from './types';

export const REBUILD_SBOMS_STORAGE_KEY = 'arc-security-rebuild-sboms';
export const REBUILD_SBOMS_LABEL = 'Rebuild SBOMs';
export const REBUILD_SBOMS_COMMAND_HELP =
  'Runs `gol build --skip-validation --generate-sbom` first so grype scans fresh SBOMs. Slower.';

/** Read the persisted "rebuild SBOMs" preference, defaulting to on if unset or if storage is unavailable. */
export function readRebuildSbomsPreference(): boolean {
  try {
    const stored = localStorage.getItem(REBUILD_SBOMS_STORAGE_KEY);
    return stored === null ? true : stored === 'true';
  } catch {
    return true;
  }
}

/** Persist the "rebuild SBOMs" preference, tolerating a throwing/unavailable localStorage. */
export function writeRebuildSbomsPreference(value: boolean): void {
  try {
    localStorage.setItem(REBUILD_SBOMS_STORAGE_KEY, String(value));
  } catch {
    // best effort — storage may be unavailable (private browsing, quota, etc.)
  }
}

export function shouldPollScanStatus(status: ScanStatus): boolean {
  return status === 'building' || status === 'scanning';
}
