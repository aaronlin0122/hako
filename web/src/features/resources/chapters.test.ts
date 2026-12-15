import { describe, expect, test } from 'vite-plus/test';
import { chapters } from './chapters';

describe('chapters', () => {
  test('finds headings and where they start', () => {
    const text = '序章 雨夜\n他走了。\n\n　第一章　出發\n第一天，他說。\n第2回 歸來\r\n文字\n第十二卷\n後記';
    expect(chapters([text]).map((c) => c.title)).toEqual([
      '序章 雨夜',
      '第一章　出發',
      '第2回 歸來',
      '第十二卷',
      '後記',
    ]);
    const second = chapters([text])[1]!;
    expect(text.slice(second.at, second.at + 3)).toBe('第一章');
  });

  test('leaves out lines that only start like a heading', () => {
    const text =
      '第一章\n第一天就下雨了。\n第二章\n第三章開始了，這是一句很長很長的句子，寫在正文裡面，不應該被當成標題來看待，因為它實在太長了太長了。\n第四章\n序幕拉開';
    expect(chapters([text]).map((c) => c.title)).toEqual(['第一章', '第二章', '第四章']);
  });

  test('counts where headings start across parts', () => {
    const parts = ['第一章\n文字\n', '第二章\n文字\n', '第三章\n'];
    const found = chapters(parts);
    expect(found.map((c) => parts.join('').slice(c.at, c.at + 3))).toEqual(['第一章', '第二章', '第三章']);
  });

  test('takes text with fewer than three headings for unchaptered', () => {
    expect(chapters(['第一章\n文字\n第二章\n文字'])).toEqual([]);
  });
});
