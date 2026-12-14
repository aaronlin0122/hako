import { Check, Link2 } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { copyLabel, useCopy } from '@/lib/clipboard';
import { m } from '@/paraglide/messages';

/** Copies a link that opens this episode at the second playing now. */
export function CopyMoment({ link }: { link: () => string }) {
  const copied = useCopy();
  const label = copyLabel(copied.state, m.player_copy_moment());
  return (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={label}
      title={label}
      onClick={() => copied.copy(link())}
      className="text-subtle-foreground hover:text-foreground"
    >
      {copied.state === 'copied' ? <Check /> : <Link2 />}
    </Button>
  );
}
