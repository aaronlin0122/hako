import { Link } from '@tanstack/react-router';
import type { FileItem } from '@/api/client';
import { m } from '@/paraglide/messages';

type Tag = FileItem['tag'];

/** A category's name, as a folder's tag shows it. */
export function tagLabel(tag: Tag): string {
  switch (tag) {
    case 'anime':
      return m.nav_anime();
    case 'manga':
      return m.nav_manga();
    case 'music':
      return m.nav_music();
    case 'general':
      return m.files_tag_general_name();
  }
}

/** A link to the page of the item a folder is. */
export function ItemLink({ item, className }: { item: FileItem; className?: string }) {
  const label = m.files_open_item();
  switch (item.tag) {
    case 'anime':
      return (
        <Link to="/works/$workId" params={{ workId: item.id }} className={className}>
          {label}
        </Link>
      );
    case 'manga':
      return (
        <Link to="/manga/$mangaId" params={{ mangaId: item.id }} className={className}>
          {label}
        </Link>
      );
    case 'music':
      return (
        <Link to="/music/$albumId" params={{ albumId: item.id }} className={className}>
          {label}
        </Link>
      );
    case 'general':
      return (
        <Link to="/resources/$id" params={{ id: item.id }} className={className}>
          {label}
        </Link>
      );
  }
}
