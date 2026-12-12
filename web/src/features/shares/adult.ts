import { useCallback, useState } from 'react';

const key = (token: string) => `hako.share.adult.${token}`;

/**
 * Whether the visitor said they are an adult for this link, remembered
 * for the tab, so moving between the series and its volumes asks once.
 */
export function useAdult(token: string): [boolean, () => void] {
  const [adult, setAdult] = useState(() => sessionStorage.getItem(key(token)) === '1');
  const confirm = useCallback(() => {
    sessionStorage.setItem(key(token), '1');
    setAdult(true);
  }, [token]);
  return [adult, confirm];
}
