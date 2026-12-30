// @vitest-environment node
import { describe, expect, it } from 'vitest';
import {
  NOTIFICATION_REBASE_HANDED_OVER,
  NOTIFICATION_REBASE_RESOLVED,
  NOTIFICATION_REBASE_ROLLED_BACK,
  SEVERITY_FLOORS,
  getCategoryFromType,
  meetsSeverity,
} from './notification-types';

describe('severity axes', () => {
  it('offers exactly info/warning/error as floors, never success', () => {
    expect(SEVERITY_FLOORS).toEqual(['info', 'warning', 'error']);
    expect(SEVERITY_FLOORS).not.toContain('success');
  });

  it('every offered floor is satisfiable by itself', () => {
    // A floor nothing can clear would silently mute a category.
    for (const floor of SEVERITY_FLOORS) {
      expect(meetsSeverity(floor, floor)).toBe(true);
    }
  });

  it('treats success as off-ladder, matching Go SeverityRank', () => {
    // Success must fail every floor, so that delivery depends solely on
    // includeSuccess rather than accidentally passing the lowest floor.
    for (const floor of SEVERITY_FLOORS) {
      expect(meetsSeverity('success', floor)).toBe(false);
    }
  });

  it('drops unrecognised severities at every floor', () => {
    for (const floor of SEVERITY_FLOORS) {
      expect(meetsSeverity('bogus', floor)).toBe(false);
    }
  });
});

describe('assisted rebase events', () => {
  it.each([
    NOTIFICATION_REBASE_HANDED_OVER,
    NOTIFICATION_REBASE_RESOLVED,
    NOTIFICATION_REBASE_ROLLED_BACK,
  ])('files %s under Git, as Go CategoryOf does', (type) => {
    expect(getCategoryFromType(type)).toBe('refresh');
  });
});
