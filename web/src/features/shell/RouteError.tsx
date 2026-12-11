import { useQueryErrorResetBoundary } from '@tanstack/react-query';
import { useRouter, type ErrorComponentProps } from '@tanstack/react-router';
import { errorMessage, errorStatus } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { m } from '@/paraglide/messages';

/** A page that could not load: what went wrong, a retry and the way home. */
export function RouteError({ error, reset }: ErrorComponentProps) {
  const router = useRouter();
  const queries = useQueryErrorResetBoundary();
  const missing = errorStatus(error) === 404;
  return (
    <main className="mx-auto flex max-w-[560px] flex-col items-start gap-3 px-6 pt-24 pb-24">
      <h1 className="text-[28px] font-bold">{missing ? m.not_found_title() : m.route_error_title()}</h1>
      <p className="text-muted-foreground">{errorMessage(error)}</p>
      <div className="mt-3 flex gap-2.5">
        {!missing && (
          <Button
            onClick={() => {
              queries.reset();
              reset();
              void router.invalidate();
            }}
          >
            {m.route_error_retry()}
          </Button>
        )}
        <a href="/" className={buttonVariants({ variant: missing ? 'primary' : 'outline' })}>
          {m.not_found_home()}
        </a>
      </div>
    </main>
  );
}

/** An address no page answers. */
export function NotFound() {
  return (
    <main className="mx-auto flex max-w-[560px] flex-col items-start gap-3 px-6 pt-24 pb-24">
      <h1 className="text-[28px] font-bold">{m.not_found_title()}</h1>
      <a href="/" className={`mt-3 ${buttonVariants()}`}>
        {m.not_found_home()}
      </a>
    </main>
  );
}
