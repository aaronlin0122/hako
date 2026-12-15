import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { Button, buttonVariants } from '@/components/ui/button';
import { cn } from 'cn';
import { PathPicker } from '../PathPicker';
import { ImportProgress } from '../import/ImportProgress';
import { keywordFromPath } from '../import/keyword';
import { ChooseBook, type Book } from './ChooseBook';
import { ChooseVolumes } from './ChooseVolumes';
import { m } from '@/paraglide/messages';
import { pageTitle } from '@/components/ui/headings';

type Step =
  | { at: 'files' }
  | { at: 'book'; source: string }
  | { at: 'confirm'; source: string; book: Book }
  | { at: 'progress'; mangaId: number; jobId: number; title: string };

const steps = [m.import_step_files(), m.manga_import_step_book(), m.import_step_confirm(), m.import_step_start()];

/**
 * Import manga: choose a folder of volumes or one volume on this computer,
 * the Bangumi book (searched from its name) or a title typed by hand, check
 * each volume's number, then watch it run.
 */
export function MangaImportPage({
  source,
  here,
  title,
  r18,
}: {
  source?: string;
  /** A folder in the library that becomes the series where it is. */
  here?: string;
  title?: string;
  r18?: boolean;
}) {
  const first = here ?? source;
  const [step, setStep] = useState<Step>(first ? { at: 'book', source: first } : { at: 'files' });
  const current = { files: 0, book: 1, confirm: 2, progress: 3 }[step.at];

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-baseline gap-x-8 gap-y-3">
        <h1 className={pageTitle}>{m.manga_import_title()}</h1>
        <ol className="flex flex-wrap gap-x-6 gap-y-1">
          {steps.map((label, i) => (
            <li
              key={label}
              aria-current={i === current ? 'step' : undefined}
              className={cn(
                'whitespace-nowrap',
                i === current
                  ? 'font-semibold text-foreground'
                  : i < current
                    ? 'text-muted-foreground'
                    : 'text-subtle-foreground',
              )}
            >
              {i + 1}　{label}
            </li>
          ))}
        </ol>
      </div>

      {step.at === 'files' && <ChooseSource onChoose={(path) => setStep({ at: 'book', source: path })} />}
      {step.at === 'book' && (
        <div className="flex flex-col gap-6">
          <div className="flex max-w-[720px] items-center gap-3">
            <span className="text-subtle-foreground">{m.import_source()}</span>
            <span className="min-w-0 flex-1 truncate font-mono text-[13px]">{step.source}</span>
            {!here && (
              <Button variant="ghost" size="sm" onClick={() => setStep({ at: 'files' })}>
                {m.import_source_change()}
              </Button>
            )}
          </div>
          <ChooseBook
            initialKeyword={(step.source === source && title) || keywordFromPath(step.source)}
            onChoose={(book) => setStep({ at: 'confirm', source: step.source, book })}
          />
        </div>
      )}
      {step.at === 'confirm' && (
        <ChooseVolumes
          book={step.book}
          source={step.source}
          here={here}
          markR18={step.source === source && r18 === true}
          onBack={() => setStep({ at: 'book', source: step.source })}
          onStarted={(mangaId, jobId, title) => setStep({ at: 'progress', mangaId, jobId, title })}
        />
      )}
      {step.at === 'progress' && (
        <ImportProgress
          jobId={step.jobId}
          title={step.title}
          area="/manga"
          open={
            <Link to="/manga/$mangaId" params={{ mangaId: step.mangaId }} className={buttonVariants()}>
              {m.import_open_work()}
            </Link>
          }
          onAgain={() => setStep({ at: 'files' })}
        />
      )}
    </div>
  );
}

/** Step 1: a folder of volumes, or one volume, chosen in a browser of this computer. */
function ChooseSource({ onChoose }: { onChoose: (path: string) => void }) {
  const [open, setOpen] = useState(true);
  return (
    <div className="flex max-w-[720px] flex-col items-start gap-4">
      <p className="text-muted-foreground">{m.manga_import_source_intro()}</p>
      <Button onClick={() => setOpen(true)}>{m.picker_browse()}</Button>
      <PathPicker
        open={open}
        onClose={() => setOpen(false)}
        onChoose={onChoose}
        accept="manga"
        title={m.manga_import_source_title()}
      />
    </div>
  );
}
