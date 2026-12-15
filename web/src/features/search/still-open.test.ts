import { describe, expect, test } from 'vite-plus/test';
import type { User } from '@/api/client';
import type { Hit } from './recent';
import { stillOpen } from './still-open';

const friend = (permissions: Partial<User['permissions']>): User => ({
  id: 2,
  username: 'mei',
  displayName: 'Mei',
  role: 'friend',
  permissions: {
    anime: 'view',
    manga: 'view',
    music: 'view',
    resources: 'view',
    r18: false,
    canUpload: false,
    uploadQuotaBytes: 0,
    canOrganize: false,
    canTrash: false,
    skipReview: false,
    canShare: false,
    ...permissions,
  },
  blurR18: true,
  disabled: false,
  createdAt: '2026-12-01T00:00:00Z',
});

const work: Hit = { kind: 'work', id: 1, title: 'w', sub: '', poster: { hasPoster: true, version: 1 } };
const r18Manga: Hit = { kind: 'manga', id: 2, title: 'm', sub: '', cover: { hasCover: true, version: 1, r18: true } };
const resource: Hit = { kind: 'resource', id: 3, title: 'r', sub: '' };

describe('kept search results', () => {
  test('stay while the friend may open them', () => {
    expect(stillOpen(work, friend({}))).toBe(true);
    expect(stillOpen(resource, friend({}))).toBe(true);
    expect(stillOpen(r18Manga, friend({ r18: true }))).toBe(true);
  });

  test('go once their kind or R18 is taken away', () => {
    expect(stillOpen(work, friend({ anime: 'none' }))).toBe(false);
    expect(stillOpen(resource, friend({ resources: 'none' }))).toBe(false);
    expect(stillOpen(r18Manga, friend({}))).toBe(false);
  });

  test('all stay for the admin', () => {
    const admin = { ...friend({ anime: 'none', manga: 'none', resources: 'none' }), role: 'admin' as const };
    expect([work, r18Manga, resource].every((h) => stillOpen(h, admin))).toBe(true);
  });
});
