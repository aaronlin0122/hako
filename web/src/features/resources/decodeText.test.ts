import { describe, expect, test } from 'vite-plus/test';
import { decodeText } from './decodeText';

const bytes = (...b: number[]) => Uint8Array.from(b);
// 「這是測試的文字。」 in Big5, and 「这是测试的文字。」 in GBK.
const big5 = bytes(0xb3, 0x6f, 0xac, 0x4f, 0xb4, 0xfa, 0xb8, 0xd5, 0xaa, 0xba, 0xa4, 0xe5, 0xa6, 0x72, 0xa1, 0x43);
const gbk = bytes(0xd5, 0xe2, 0xca, 0xc7, 0xb2, 0xe2, 0xca, 0xd4, 0xb5, 0xc4, 0xce, 0xc4, 0xd7, 0xd6, 0xa1, 0xa3);

describe('decodeText', () => {
  test('reads UTF-8, even cut off inside a character', () => {
    const utf8 = new TextEncoder().encode('第一章　開始');
    expect(decodeText(utf8)).toBe('第一章　開始');
    expect(decodeText(utf8.slice(0, -1))).toBe('第一章　開');
  });

  test('keeps UTF-8 with one broken byte in a long text', () => {
    const text = '第一章　開始。'.repeat(400);
    const utf8 = new TextEncoder().encode(text);
    const broken = Uint8Array.from([...utf8.slice(0, 30), 0xff, ...utf8.slice(30)]);
    expect(decodeText(broken)).toBe(`${text.slice(0, 10)}\uFFFD${text.slice(10)}`);
  });

  test('reads Big5 among plenty of ASCII as Big5', () => {
    const ascii = new TextEncoder().encode('Readme for the folder below. '.repeat(100));
    expect(decodeText(Uint8Array.from([...ascii, ...big5]))).toContain('這是測試的文字。');
  });

  test('tells Big5 from GBK', () => {
    expect(decodeText(big5)).toBe('這是測試的文字。');
    expect(decodeText(gbk)).toBe('这是测试的文字。');
  });

  test('follows a UTF-16 byte order mark', () => {
    expect(decodeText(bytes(0xff, 0xfe, 0x2c, 0x7b))).toBe('第');
  });
});
