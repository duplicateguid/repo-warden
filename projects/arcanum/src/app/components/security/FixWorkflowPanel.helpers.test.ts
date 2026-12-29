// @vitest-environment node
import { describe, expect, it } from 'vitest';

import { fixProgressLabel } from './FixWorkflowPanel';

describe('fixProgressLabel', () => {
  it('reports completion', () => {
    expect(fixProgressLabel(true, false)).toBe('✅ Fix Complete');
  });

  it('reports failure', () => {
    expect(fixProgressLabel(false, true)).toBe('❌ Fix Failed');
  });

  it('reports in-progress when neither done nor failed', () => {
    expect(fixProgressLabel(false, false)).toBe('🔧 Fix in Progress');
  });

  it('prefers completion when both flags are set', () => {
    expect(fixProgressLabel(true, true)).toBe('✅ Fix Complete');
  });
});
