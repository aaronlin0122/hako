import { Check, Link2 } from 'lucide-react';
import { useEffect, useState } from 'react';
import { Button } from '@/components/ui/button';
import { copyText } from '@/lib/clipboard';
import { m } from '@/paraglide/messages';

/** Copies a link that opens this episode at the second playing now. */
export function CopyMoment({ link }: { link: () => string }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 2000);
    return () => window.clearTimeout(timer);
  }, [copied]);

  const label = copied ? m.common_copied() : m.player_copy_moment();
  return (
    <Button
      variant="ghost"
      size="icon-sm"
      aria-label={label}
      title={label}
      onClick={() => void copyText(link()).then(() => setCopied(true))}
      className="text-subtle-foreground hover:text-foreground"
    >
      {copied ? <Check /> : <Link2 />}
    </Button>
  );
}
