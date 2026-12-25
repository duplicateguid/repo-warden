import { describe, expect, it } from 'vitest';

import { getSliderValues } from '../../../packages/ui/src/slider';

describe('getSliderValues', () => {
  it.each([
    { name: 'controlled values', value: [25, 75], defaultValue: undefined, min: 0, max: 100, expected: [25, 75] },
    { name: 'default values', value: undefined, defaultValue: [10, 90], min: 0, max: 100, expected: [10, 90] },
    { name: 'range fallback', value: undefined, defaultValue: undefined, min: 5, max: 55, expected: [5, 55] },
  ])('uses $name', ({ value, defaultValue, min, max, expected }) => {
    expect(getSliderValues(value, defaultValue, min, max)).toEqual(expected);
  });
});
