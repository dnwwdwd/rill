import { describe, expect, it } from 'vitest';
import { joinTranslationSegments } from '@/utils/translationStream';

describe('joinTranslationSegments', () => {
  it('joins inline fragments without forcing paragraph breaks', () => {
    expect(joinTranslationSegments(['周一，', '美国商务部宣布', '将采取行动。'])).toBe('周一，美国商务部宣布将采取行动。');
  });

  it('keeps normal word spacing for latin text', () => {
    expect(joinTranslationSegments(['The US Commerce', 'Department announced', 'new rules.'])).toBe('The US Commerce Department announced new rules.');
  });

  it('ignores empty stream slots and collapses whitespace', () => {
    expect(joinTranslationSegments(['第一段', undefined, '', '  第二段  '])).toBe('第一段第二段');
  });
});
