export interface Cantrip {
  description: string;
  run: string;
  scope: string;
  group?: string;
  output?: string;
  trigger?: string;
  ecosystem?: string;
  condition?: string;
  /** Shown in place of the cantrip when its condition fails. */
  reason?: string;
  confirm?: boolean;
  detach?: boolean;
  repos?: string;
  core?: boolean;
}

export interface CantripResult {
  name: string;
  repo: string;
  output: string;
  exitCode: number;
  duration: number;
  error?: string;
}

export interface RuneInfo {
  name: string;
  version: string;
  shortDescription: string;
  enabled: boolean;
  author?: string;
  source?: { type: string; url?: string };
  subcommands?: string[];
}

export interface AspectInfo {
  name: string;
  version: string;
  shortDescription: string;
  enabled: boolean;
  type: string;
  author?: string;
  tabs?: { id: string; label: string }[];
  /** Essential built-in aspect. */
  core?: boolean;
  /** Cannot be disabled. */
  locked?: boolean;
  /** Ships with Arcanum: can be disabled (unless locked) but not removed. */
  bundled?: boolean;
}

export type InstalledPluginType = 'rune' | 'aspect';

export interface InstalledPlugin {
  name: string;
  type: InstalledPluginType;
  shortDescription: string;
}
