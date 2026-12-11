// Sets light or dark and the accent before the page draws, so it does not
// flash the wrong colours. src/lib/theme.ts keeps them in step afterwards.
(function () {
  var root = document.documentElement;
  var choice = localStorage.getItem('hako.theme');
  var dark = choice === 'dark' || (choice !== 'light' && matchMedia('(prefers-color-scheme: dark)').matches);
  root.dataset.theme = dark ? 'dark' : 'light';
  root.dataset.accent = localStorage.getItem('hako.accent') || 'vermilion';
})();
