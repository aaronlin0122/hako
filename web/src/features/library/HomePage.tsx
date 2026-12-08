import { Link } from '@tanstack/react-router';
import type { User } from '@/api/client';

/** The anime shelf. Until import exists (phase 2) it explains what comes next. */
export function HomePage({ user }: { user: User }) {
  return (
    <main className="mx-auto flex max-w-[1240px] flex-col gap-3 px-6 pt-16 pb-24 md:px-12">
      <h1 className="text-[28px] font-bold">媒體庫還是空的</h1>
      {user.role === 'admin' ? (
        <p className="max-w-[560px] leading-relaxed text-fg-muted">
          匯入動漫會在下一版加入。現在可以先到
          <Link to="/admin/users" className="mx-1 underline underline-offset-4 hover:text-fg">
            後台
          </Link>
          邀請朋友，或確認媒體庫的位置。
        </p>
      ) : (
        <p className="text-fg-muted">還沒有放進任何作品，晚點再來看看。</p>
      )}
    </main>
  );
}
