import { describe, expect, it } from 'vitest';
import { isSSEHeartbeat, parseSSEFrame } from './client';

describe('isSSEHeartbeat', () => {
  it.each([
    [': keep-alive', true],
    ['   : padded comment', true],
    [':', true],
    ['event: step', false],
    ['data: {}', false],
    ['', false],
  ])('classifies %j as heartbeat=%s', (block, expected) => {
    expect(isSSEHeartbeat(block)).toBe(expected);
  });
});

describe('parseSSEFrame', () => {
  it('extracts event and data fields from a well-formed block', () => {
    expect(parseSSEFrame('event: step\ndata: {"step":1}')).toEqual({
      event: 'step',
      data: '{"step":1}',
    });
  });

  it('returns empty strings when fields are absent', () => {
    expect(parseSSEFrame('id: 7\nretry: 1000')).toEqual({ event: '', data: '' });
  });

  it('keeps the last value when a field repeats', () => {
    expect(parseSSEFrame('data: first\ndata: second')).toEqual({ event: '', data: 'second' });
  });

  it('ignores lines that lack the exact field prefix', () => {
    expect(parseSSEFrame('event:no-space\ndata: ok')).toEqual({ event: '', data: 'ok' });
  });

  it('preserves embedded colons and JSON in the data payload', () => {
    expect(parseSSEFrame('event: done\ndata: {"prURL":"https://x/y","status":"ok"}')).toEqual({
      event: 'done',
      data: '{"prURL":"https://x/y","status":"ok"}',
    });
  });
});
