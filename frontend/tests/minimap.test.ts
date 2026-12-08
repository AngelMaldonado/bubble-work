import { describe, expect, test } from 'bun:test';
import { bandSections, grillDot, roundSections, type GrillState } from '../src/lib/minimap';

describe('bandSections', () => {
  test('bands in buoyancy order, empty ones dropped, each bubble a jump', () => {
    const s = bandSections([
      { id: 'b1', name: 'Rip one', life: 'rip' },
      { id: 'b2', name: 'Hot one', life: 'hot' },
      { id: 'b3', name: 'Hot two', life: 'hot' },
    ]);
    expect(s.map((x) => x.key)).toEqual(['hot', 'rip']);
    expect(s[0].anchor).toBe('band-hot');
    expect(s[0].dot).toBe('var(--hot)');
    expect(s[0].items).toEqual([{ anchor: 'bw-b2', name: 'Hot one' }, { anchor: 'bw-b3', name: 'Hot two' }]);
  });
});

describe('roundSections', () => {
  const qs = [
    { id: 'Q3', title: 'Third', round: 2, state: 'blocked' as GrillState },
    { id: 'Q1', title: 'First', round: 1, state: 'answered' as GrillState },
    { id: 'Q2', title: 'Second', round: 1, state: 'frontier' as GrillState },
    { id: 'Q4', title: 'Fourth', round: 3, state: 'answered' as GrillState },
  ];

  test('rounds in order, questions as jumps coloured by state', () => {
    const s = roundSections(qs, (q) => q.state);
    expect(s.map((x) => x.anchor)).toEqual(['round-1', 'round-2', 'round-3']);
    expect(s[0].items).toEqual([
      { anchor: 'q-Q1', name: 'Q1 · First', dot: grillDot.answered },
      { anchor: 'q-Q2', name: 'Q2 · Second', dot: grillDot.frontier },
    ]);
  });

  test('a round takes the colour of what is left in it', () => {
    const s = roundSections(qs, (q) => q.state);
    expect(s.map((x) => x.dot)).toEqual([grillDot.frontier, grillDot.blocked, grillDot.answered]);
  });

  test('the state comes from the caller, so a draft unlocks a child', () => {
    const s = roundSections(qs, (q) => (q.id === 'Q3' ? 'frontier' : q.state));
    expect(s[1].items[0].dot).toBe(grillDot.frontier);
  });
});
