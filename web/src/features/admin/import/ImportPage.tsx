import { useState } from 'react';
import type { BangumiSubject } from '@/api/client';
import { cn } from '@/lib/cn';
import { ChooseFiles } from './ChooseFiles';
import { ChooseWork } from './ChooseWork';
import { ImportProgress } from './ImportProgress';
import { keywordFromPath } from './keyword';

type Step =
  | { at: 'work' }
  | { at: 'files'; subject: BangumiSubject }
  | { at: 'progress'; workId: number; jobId: number; title: string };

const steps = ['選擇作品', '選擇檔案', '開始匯入'] as const;

/** Import anime in three steps: pick the Bangumi work, the files, then watch it run. */
export function ImportPage({ source }: { source?: string }) {
  const [step, setStep] = useState<Step>({ at: 'work' });
  const current = { work: 0, files: 1, progress: 2 }[step.at];

  return (
    <div className="flex flex-col gap-8">
      <div className="flex flex-wrap items-baseline gap-x-8 gap-y-3">
        <h1 className="text-xl font-semibold">匯入動漫</h1>
        <ol className="flex gap-6">
          {steps.map((label, i) => (
            <li
              key={label}
              aria-current={i === current ? 'step' : undefined}
              className={cn(i === current ? 'font-semibold text-fg' : i < current ? 'text-fg-muted' : 'text-fg-faint')}
            >
              {i + 1}　{label}
            </li>
          ))}
        </ol>
      </div>

      {step.at === 'work' && (
        <ChooseWork
          initialKeyword={source ? keywordFromPath(source) : undefined}
          onChoose={(subject) => setStep({ at: 'files', subject })}
        />
      )}
      {step.at === 'files' && (
        <ChooseFiles
          subject={step.subject}
          initialSource={source}
          onBack={() => setStep({ at: 'work' })}
          onStarted={(workId, jobId, title) => setStep({ at: 'progress', workId, jobId, title })}
        />
      )}
      {step.at === 'progress' && (
        <ImportProgress
          workId={step.workId}
          jobId={step.jobId}
          title={step.title}
          onAgain={() => setStep({ at: 'work' })}
        />
      )}
    </div>
  );
}
