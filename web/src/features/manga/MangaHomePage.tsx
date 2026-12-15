import { cn } from 'cn';
import { Link } from '@tanstack/react-router';
import { pageFrame } from '@/components/ui/page';
import { Upload } from 'lucide-react';
import { buttonVariants } from '@/components/ui/button';
import { canUpload } from '@/features/auth/guard';
import { ParaglideMessage } from '@inlang/paraglide-js-react';
import { $api, type ReadingItem, type User } from '@/api/client';
import { Progress } from '@/components/ui/progress';
import { Row } from '@/components/ui/row';
import { useTitle } from '@/components/ui/use-title';
import { m } from '@/paraglide/messages';
import { Cover } from './Cover';
import { HideFromContinue, clearOfHide, hideCorner } from './HideFromContinue';
import { SeriesTile } from './SeriesTile';
import { pageLabel, volumeLabel } from './volume';

const page = `${pageFrame} flex flex-col`;

/** Where the reader left off, then every series, the latest added first. */
export function MangaHomePage({ user }: { user: User }) {
  const { data } = $api.useSuspenseQuery('get', '/manga/home');
  useTitle(m.nav_manga());

  if (data.series.length === 0) {
    return (
      <main id="main" className={`${page} items-start gap-3 pt-20 pb-24`}>
        <h1 className="text-[28px] font-bold">{m.manga_empty_title()}</h1>
        {user.role === 'admin' ? (
          <p className="max-w-[560px] leading-relaxed text-muted-foreground">
            <ParaglideMessage
              message={m.manga_empty_admin}
              markup={{
                link: ({ children }) => (
                  <Link to="/admin/manga/import" className="mx-1 text-primary underline underline-offset-4">
                    {children}
                  </Link>
                ),
              }}
            />
          </p>
        ) : (
          <p className="text-muted-foreground">{m.manga_empty_friend()}</p>
        )}
        {user.role !== 'admin' && canUpload(user) && (
          <Link to="/resources/new" search={{ manga: '1' }} className={buttonVariants({ className: 'mt-3' })}>
            <Upload size={16} />
            {m.manga_upload()}
          </Link>
        )}
      </main>
    );
  }

  return (
    <main id="main" className={`${page} gap-12 pt-5 pb-24 md:pt-8`}>
      <h1 className="sr-only">{m.nav_manga()}</h1>
      {canUpload(user) && (
        <Link
          to="/resources/new"
          search={{ manga: '1' }}
          className={buttonVariants({ variant: 'outline', className: 'self-end max-md:-mb-6' })}
        >
          <Upload size={16} />
          {m.manga_upload()}
        </Link>
      )}
      {data.continue.length > 0 && (
        <Row title={m.manga_continue()} className="gap-4">
          {data.continue.map((item) => (
            <ReadingCard key={item.volume.id} item={item} />
          ))}
        </Row>
      )}
      <section className="flex flex-col gap-4">
        <div className="flex items-baseline gap-3">
          <h2 className="text-lg font-semibold">{m.manga_shelf()}</h2>
          <span className="text-[13px] text-subtle-foreground">
            {m.manga_series_count({ count: data.series.length })}
          </span>
        </div>
        <div className="grid grid-cols-3 gap-x-3 gap-y-6 sm:grid-cols-[repeat(auto-fill,minmax(160px,1fr))] sm:gap-x-5">
          {data.series.map((s) => (
            <SeriesTile key={s.id} series={s} />
          ))}
        </div>
      </section>
    </main>
  );
}

/** A volume to go on with: the series' cover beside where the reader stopped. */
function ReadingCard({ item }: { item: ReadingItem }) {
  // The remove button sits beside the link, not in it.
  return (
    <div className="group relative shrink-0 snap-start">
      <ReadingLink item={item} />
      <HideFromContinue seriesId={item.series.id} className={hideCorner} />
    </div>
  );
}

function ReadingLink({ item }: { item: ReadingItem }) {
  return (
    <Link
      to="/read/$volumeId"
      params={{ volumeId: item.volume.id }}
      className="group flex w-[280px] gap-3.5 rounded-xl border border-border-soft bg-card p-3 shadow-card transition hover:shadow-lift"
    >
      <Cover series={item.series} className="w-[72px] shrink-0 rounded-md" />
      <span className="flex min-w-0 flex-1 flex-col gap-1 py-1">
        <span className={cn('line-clamp-2 leading-snug font-semibold', clearOfHide)}>{item.series.title}</span>
        <span className="text-[13px] text-muted-foreground">{volumeLabel(item.volume)}</span>
        <span className="mt-auto text-[12px] text-subtle-foreground">{pageLabel(item.page, item.pages)}</span>
        {item.page > 0 && (
          <Progress
            aria-label={m.manga_read_progress()}
            value={((item.page + 1) / Math.max(1, item.pages)) * 100}
            className="h-1"
          />
        )}
      </span>
    </Link>
  );
}
