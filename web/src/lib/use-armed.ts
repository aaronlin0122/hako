import { useEffect, useState } from 'react';

/** How long a destructive button waits for its second tap. */
const armedFor = 4000;

/**
 * A two-tap confirmation: the first tap arms, the second acts. It disarms by
 * itself after a few seconds, because Safari on iPhone does not move focus
 * when you tap elsewhere, so onBlur alone would leave it armed.
 */
export function useArmed<T>(): [T | undefined, (value: T | undefined) => void] {
  const [armed, setArmed] = useState<T>();
  useEffect(() => {
    if (armed === undefined) return;
    const timer = setTimeout(() => setArmed(undefined), armedFor);
    return () => clearTimeout(timer);
  }, [armed]);
  return [armed, setArmed];
}
