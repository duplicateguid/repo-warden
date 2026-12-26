/** Test helper: the sample of `gol stats --json` that the backend is tested with. */
import sample from '../../../internal/golemstats/testdata/stats-v1.json';
import type { GolemAchievement, GolemStatsDetail } from '../api/client';

export const GOLEM = sample as unknown as GolemStatsDetail;

export const ICON = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><circle cx="32" cy="32" r="30" fill="#c90"/></svg>';

export const GOLEM_ACHIEVEMENTS: GolemAchievement[] = [
  { id: 'ten', title: 'Ten in a row', description: 'ten passes', earned: true, progress: 0.2, detail: 'best 10', group: 'runs', tier: 'bronze', tiers: ['bronze', 'silver'], icon: ICON },
  { id: 'owl', title: 'Night owl', description: 'a late run', earned: true, progress: 1, group: 'runs', icon: ICON },
  { id: 'diet', title: 'Diet', description: 'fewer packages', earned: false, progress: 0.5, detail: '10%', group: 'security' },
];
