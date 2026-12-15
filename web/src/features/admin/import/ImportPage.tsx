import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import type { BangumiSubject } from '@/api/client';
import { Button, buttonVariants } from '@/components/ui/button';
import { cn } from 'cn';
import { PathPicker } from '../PathPicker';
import { ChooseFiles } from './ChooseFiles';
import { ChooseWork } from './ChooseWork';
import { ImportProgress } from './ImportProgress';
import { keywordFromPath } from './keyword';
import { m } from '@/paraglide/messages';
import { pageTitle } from '@/components/ui/headings';

type Step =
  | { at: 'files' }
  | { at: 'work'; source: string }
  | { at: 'confirm'; source: string; subject: BangumiSubject }
  | { at: 'progress'; workId: number; jobId: number; title: string };

const steps = [m.import_step_files(), m.import_step_work(), m.import_step_confirm(), m.import_step_start()];

/**
 * Import anime: choose the files on this computer, the Bangumi work (searched
 * from their name), check what each file is, then watch it run.
 */
export function ImportPage({ source, here }: { source?: string; here?: string }) {
  const first = here ?? source;
  const [step, setStep] = useState<Step>(first ? { at: 'work', source: first } : { at: 'files' });
  const current = { files: 0, work: 1, confirm: 2, progress: 3 }[step.at];

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-baseline gap-x-8 gap-y-3">
        <h1 className={pageTitle}>{m.admin_import_anime()}</h1>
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

      {step.at === 'files' && <ChooseSource onChoose={(path) => setStep({ at: 'work', source: path })} />}
      {step.at === 'work' && (
        <div className="flex flex-col gap-6">
          <SourceLine source={step.source} onChange={here ? undefined : () => setStep({ at: 'files' })} />
          <ChooseWork
            initialKeyword={keywordFromPath(step.source)}
            onChoose={(subject) => setStep({ at: 'confirm', source: step.source, subject })}
          />
        </div>
      )}
      {step.at === 'confirm' && (
        <ChooseFiles
          subject={step.subject}
          source={step.source}
          here={here}
          onBack={() => setStep({ at: 'work', source: step.source })}
          onStarted={(workId, jobId, title) => setStep({ at: 'progress', workId, jobId, title })}
        />
      )}
      {step.at === 'progress' && (
        <ImportProgress
          jobId={step.jobId}
          title={step.title}
          area="/anime"
          open={
            <Link to="/works/$workId" params={{ workId: step.workId }} className={buttonVariants()}>
              {m.import_open_work()}
            </Link>
          }
          onAgain={() => setStep({ at: 'files' })}
        />
      )}
    </div>
  );
}

/** Step 1: a folder of episodes or a single video, chosen in a browser of this computer. */
function ChooseSource({ onChoose }: { onChoose: (path: string) => void }) {
  const [open, setOpen] = useState(true);
  return (
    <div className="flex max-w-[720px] flex-col items-start gap-4">
      <p className="text-muted-foreground">{m.import_source_intro()}</p>
      <Button onClick={() => setOpen(true)}>{m.picker_browse()}</Button>
      <PathPicker
        open={open}
        onClose={() => setOpen(false)}
        onChoose={onChoose}
        accept="video"
        title={m.import_source_title()}
      />
    </div>
  );
}

function SourceLine({ source, onChange }: { source: string; onChange?: () => void }) {
  return (
    <div className="flex max-w-[720px] items-center gap-3">
      <span className="text-subtle-foreground">{m.import_source()}</span>
      <span className="min-w-0 flex-1 truncate font-mono text-[13px]">{source}</span>
      {onChange && (
        <Button variant="ghost" size="sm" onClick={onChange}>
          {m.import_source_change()}
        </Button>
      )}
    </div>
  );
}
