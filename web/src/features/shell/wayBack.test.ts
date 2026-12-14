import { describe, expect, test } from 'vite-plus/test';
import { wayBack } from './wayBack';

describe('wayBack', () => {
  test('a resource page goes back to the resources', () => {
    expect(wayBack('/resources/12', { status: 404, code: 'resource_not_found' }).href).toBe('/resources');
  });
  test('the resources list itself goes home', () => {
    expect(wayBack('/resources', { status: 500 }).href).toBe('/');
  });
  test('an episode goes back to its work', () => {
    expect(wayBack('/watch/5/12', { status: 404, code: 'episode_not_found' }).href).toBe('/works/5');
  });
  test('an episode of a work that is gone goes home', () => {
    expect(wayBack('/watch/5/12', { status: 404, code: 'work_not_found' }).href).toBe('/');
  });
  test('anything else goes home', () => {
    expect(wayBack('/works/5', { status: 404, code: 'work_not_found' }).href).toBe('/');
    expect(wayBack('/account', new TypeError('Failed to fetch')).href).toBe('/');
  });
  test('a visitor stays on the share', () => {
    expect(wayBack('/s/abc/read/9', { status: 404, code: 'volume_not_found' }).href).toBe('/s/abc');
    expect(wayBack('/s/abc', { status: 503 }).href).toBe('/s/abc');
  });
});
