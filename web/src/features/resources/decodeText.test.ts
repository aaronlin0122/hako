import { describe, expect, test } from 'vite-plus/test';
import { decodeText, isSimplified } from './decodeText';

const bytes = (...b: number[]) => Uint8Array.from(b);
// 「這是測試的文字。」 in Big5, and 「这是测试的文字。」 in GBK.
const big5 = bytes(0xb3, 0x6f, 0xac, 0x4f, 0xb4, 0xfa, 0xb8, 0xd5, 0xaa, 0xba, 0xa4, 0xe5, 0xa6, 0x72, 0xa1, 0x43);
const gbk = bytes(0xd5, 0xe2, 0xca, 0xc7, 0xb2, 0xe2, 0xca, 0xd4, 0xb5, 0xc4, 0xce, 0xc4, 0xd7, 0xd6, 0xa1, 0xa3);

const read = (b: Uint8Array) => decodeText(b).text;

describe('decodeText', () => {
  test('reads UTF-8, even cut off inside a character', () => {
    const utf8 = new TextEncoder().encode('第一章　開始');
    expect(read(utf8)).toBe('第一章　開始');
    expect(read(utf8.slice(0, -1))).toBe('第一章　開');
  });

  test('keeps UTF-8 with one broken byte in a long text', () => {
    const text = '第一章　開始。'.repeat(400);
    const utf8 = new TextEncoder().encode(text);
    const broken = Uint8Array.from([...utf8.slice(0, 30), 0xff, ...utf8.slice(30)]);
    expect(read(broken)).toBe(`${text.slice(0, 10)}\uFFFD${text.slice(10)}`);
  });

  test('reads Big5 among plenty of ASCII as Big5', () => {
    const ascii = new TextEncoder().encode('Readme for the folder below. '.repeat(100));
    expect(read(Uint8Array.from([...ascii, ...big5]))).toContain('這是測試的文字。');
  });

  test('tells Big5 from GBK', () => {
    expect(decodeText(big5)).toEqual({ text: '這是測試的文字。', charset: 'big5' });
    expect(decodeText(gbk)).toEqual({ text: '这是测试的文字。', charset: 'gbk' });
  });

  test('reads Japanese in Shift_JIS', () => {
    const sjis = bytes(0x97, 0x88, 0x8f, 0x54, 0x82, 0xcc, 0x89, 0xef, 0x8b, 0x63, 0x82, 0xc5, 0x82, 0xb7, 0x81, 0x42);
    expect(decodeText(sjis)).toEqual({ text: '来週の会議です。', charset: 'shift_jis' });
  });

  test('reads UTF-16 without a byte order mark by its zero bytes', () => {
    const le = 'Track 01\n第一章\n';
    const units = Array.from({ length: le.length }, (_, i) => le.charCodeAt(i));
    const leBytes = Uint8Array.from(units.flatMap((u) => [u & 0xff, u >> 8]));
    const beBytes = Uint8Array.from(units.flatMap((u) => [u >> 8, u & 0xff]));
    expect(decodeText(leBytes)).toEqual({ text: le, charset: 'utf-16le' });
    expect(decodeText(beBytes)).toEqual({ text: le, charset: 'utf-16be' });
  });

  test('follows a UTF-16 byte order mark', () => {
    expect(decodeText(bytes(0xff, 0xfe, 0x2c, 0x7b))).toEqual({ text: '第', charset: 'utf-16le' });
  });
});

describe('isSimplified', () => {
  test('tells Simplified from Traditional', () => {
    expect(isSimplified('这是一个关于我们的故事，他说时间不多了。')).toBe(true);
    expect(isSimplified('這是一個關於我們的故事，他說時間不多了。')).toBe(false);
  });

  test('leaves Japanese alone', () => {
    expect(isSimplified('学校の帰り道、来週の会議、国語の授業。')).toBe(false);
    expect(isSimplified('第一章 出会い　春の風が体育館に吹いた。')).toBe(false);
  });

  test('needs a few telling characters', () => {
    expect(isSimplified('第一章 这')).toBe(false);
    expect(isSimplified('Readme: build with make.')).toBe(false);
  });
});
