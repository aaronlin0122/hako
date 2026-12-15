import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef } from 'react';
import { invalidatePaths } from '@/api/queries';

/**
 * Asks again what needs the admin once some of the work counted by running
 * ends, polled or not: a job, a backup or a download that finished or failed
 * changes what the menu's count says.
 */
export function useAttentionAfter(running: number) {
  const queryClient = useQueryClient();
  const before = useRef(running);
  useEffect(() => {
    if (running < before.current) void invalidatePaths(queryClient, '/admin/attention');
    before.current = running;
  }, [running, queryClient]);
}
