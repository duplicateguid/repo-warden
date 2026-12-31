export type { AspectInfo, Cantrip, CantripResult, CantripRunResponse, RuneInfo } from '../generated/plugins';

/** Where an installed plugin is listed in the dashboard. */
export type InstalledPluginType = 'rune' | 'aspect';

export interface InstalledPlugin {
  name: string;
  type: InstalledPluginType;
  shortDescription: string;
}
