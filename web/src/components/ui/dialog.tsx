import { Dialog as DialogPrimitive } from '@base-ui/react/dialog';
import { XIcon } from 'lucide-react';
import { createContext, use, useState, type ComponentProps } from 'react';
import { Button } from '@/components/ui/button';
import { cn } from 'cn';
import { m } from '@/paraglide/messages';

/* shadcn/ui's Dialog (Base UI, base-nova), with hako's spacing. */

/*
 * What had focus as an open-controlled dialog opened, to give it back on
 * closing. Base UI remembers it itself, but too late when a field in the
 * dialog takes focus with autoFocus as it mounts, and then focus fell to
 * the page.
 */
const OpenerContext = createContext<Element | null>(null);

function Dialog({ ...props }: DialogPrimitive.Root.Props) {
  // Read as the dialog renders open, before anything in it takes focus, and
  // kept while it closes.
  const [opener, setOpener] = useState<Element | null>(null);
  const [wasOpen, setWasOpen] = useState(false);
  if (!!props.open !== wasOpen) {
    setWasOpen(!!props.open);
    if (props.open) setOpener(document.activeElement);
  }
  return (
    <OpenerContext value={opener}>
      <DialogPrimitive.Root data-slot="dialog" {...props} />
    </OpenerContext>
  );
}

function DialogPortal({ ...props }: DialogPrimitive.Portal.Props) {
  return <DialogPrimitive.Portal data-slot="dialog-portal" {...props} />;
}

function DialogOverlay({ className, ...props }: DialogPrimitive.Backdrop.Props) {
  return (
    <DialogPrimitive.Backdrop
      data-slot="dialog-overlay"
      className={cn(
        'fixed inset-0 isolate z-50 bg-scrim/30 duration-100 supports-backdrop-filter:backdrop-blur-xs data-open:animate-in data-open:fade-in-0 data-closed:animate-out data-closed:fade-out-0',
        className,
      )}
      {...props}
    />
  );
}

function DialogContent({
  className,
  children,
  showCloseButton = true,
  ...props
}: DialogPrimitive.Popup.Props & {
  showCloseButton?: boolean;
}) {
  const opener = use(OpenerContext);
  return (
    <DialogPortal>
      <DialogOverlay />
      <DialogPrimitive.Popup
        data-slot="dialog-content"
        className={cn(
          'fixed top-1/2 left-1/2 z-50 grid max-h-[calc(100dvh-2rem)] w-full max-w-[calc(100%-2rem)] -translate-x-1/2 -translate-y-1/2 grid-cols-[minmax(0,1fr)] gap-5 overflow-y-auto rounded-xl bg-popover p-6 text-popover-foreground shadow-lift ring-1 ring-foreground/10 duration-100 outline-none sm:max-w-[520px] sm:p-7 data-open:animate-in data-open:fade-in-0 data-open:zoom-in-95 data-closed:animate-out data-closed:fade-out-0 data-closed:zoom-out-95',
          className,
        )}
        finalFocus={() =>
          opener instanceof HTMLElement && opener !== document.body && opener.isConnected ? opener : true
        }
        {...props}
      >
        {children}
        {showCloseButton && (
          <DialogPrimitive.Close
            data-slot="dialog-close"
            render={<Button variant="ghost" className="absolute top-4 right-4 sm:top-5 sm:right-5" size="icon-sm" />}
          >
            <XIcon />
            <span className="sr-only">{m.common_close()}</span>
          </DialogPrimitive.Close>
        )}
      </DialogPrimitive.Popup>
    </DialogPortal>
  );
}

function DialogHeader({ className, ...props }: ComponentProps<'div'>) {
  return <div data-slot="dialog-header" className={cn('flex flex-col gap-2 pr-8', className)} {...props} />;
}

function DialogTitle({ className, ...props }: DialogPrimitive.Title.Props) {
  return (
    <DialogPrimitive.Title
      data-slot="dialog-title"
      className={cn('text-xl leading-tight font-semibold', className)}
      {...props}
    />
  );
}

export { Dialog, DialogContent, DialogHeader, DialogTitle };
