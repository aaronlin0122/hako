import { useQuery } from '@tanstack/react-query';
import { meQuery } from '@/api/queries';

/** Whether a picture of something marked R18 is blurred: as the viewer chose, blurred until they choose. */
export function useBlurR18(r18: boolean): boolean {
  const me = useQuery(meQuery);
  return r18 && (me.data?.blurR18 ?? true);
}
