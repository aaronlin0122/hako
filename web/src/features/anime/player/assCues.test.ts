import { describe, expect, test } from 'vite-plus/test';
import { assCues } from './assCues';

const script = `[Script Info]
Title: test

[V4+ Styles]
Format: Name, Fontname
Style: Default,Arial

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:05.00,0:00:07.50,Default,,0,0,0,,{\\fad(200,200)}早安，芙莉蓮。\\N{\\i1}Good morning{\\i0}
Dialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,先說的話
Dialogue: 1,0:00:05.00,0:00:07.50,Default,,0,0,0,,{\\fad(200,200)}早安，芙莉蓮。\\N{\\i1}Good morning{\\i0}
Dialogue: 0,0:00:03.00,0:00:04.00,Sign,,0,0,0,,{\\pos(320,50)}魔法學校
Dialogue: 0,0:00:03.00,0:00:04.00,Sign,,0,0,0,,{\\p1}m 0 0 l 10 10{\\p0}
Comment: 0,0:00:03.00,0:00:04.00,Default,,0,0,0,,註解
Dialogue: 0,1:02:03.45,1:02:04.00,Default,,0,0,0,,a\\hb
`;

describe('assCues', () => {
  test('keeps dialogue as plain text, in order, once', () => {
    expect(assCues(script)).toEqual([
      { start: 1, end: 2, text: '先說的話' },
      { start: 5, end: 7.5, text: '早安，芙莉蓮。\nGood morning' },
      { start: 3723.45, end: 3724, text: 'a b' },
    ]);
  });

  test('nothing without an events section', () => {
    expect(assCues('[Script Info]\nTitle: x\n')).toEqual([]);
  });
});
