import type { Accent } from '@/api/client';

/** Light or dark: this device's choice, or the system's. */
export type ThemeChoice = 'system' | 'light' | 'dark';

const themeKey = 'hako.theme';
const accentKey = 'hako.accent';
const systemDark = matchMedia('(prefers-color-scheme: dark)');

export function themeChoice(): ThemeChoice {
  const v = localStorage.getItem(themeKey);
  return v === 'light' || v === 'dark' ? v : 'system';
}

function apply() {
  const choice = themeChoice();
  const dark = choice === 'dark' || (choice === 'system' && systemDark.matches);
  document.documentElement.dataset.theme = dark ? 'dark' : 'light';
  // The browser's bars take the page's background.
  const bg = getComputedStyle(document.documentElement).getPropertyValue('--background').trim();
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', bg);
}

export function setThemeChoice(choice: ThemeChoice) {
  if (choice === 'system') localStorage.removeItem(themeKey);
  else localStorage.setItem(themeKey, choice);
  apply();
}

/** Shows the admin's accent, and remembers it for the next first paint. */
export function showAccent(accent: Accent) {
  document.documentElement.dataset.accent = accent;
  localStorage.setItem(accentKey, accent);
}

/** Follows the system while it decides, and other tabs' choices. */
export function followTheme() {
  apply();
  systemDark.addEventListener('change', apply);
  addEventListener('storage', (e) => {
    if (e.key === themeKey) apply();
  });
}
