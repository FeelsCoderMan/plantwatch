import { PREFERS_DARK, THEME_CHANGE_MS, THEME_KEY } from "@/features/theme/constants";

export type Theme = "light" | "dark";

// initialTheme is the saved choice; with none, the system's preference. A
// saved value that isn't a theme (corrupted) means light; storage that
// can't be read counts as no choice.
export function initialTheme(): Theme {
  const saved = readSaved();
  if (saved === null) {
    return systemTheme();
  }
  return saved === "dark" ? "dark" : "light";
}

// saveTheme remembers the choice; when the browser won't store it, the
// choice lasts until the page is closed.
export function saveTheme(theme: Theme) {
  try {
    localStorage.setItem(THEME_KEY, theme);
  } catch {
    // storage blocked or full: nothing to remember it in
  }
}

// applyTheme switches the page's colour tokens (see tokens.css).
export function applyTheme(theme: Theme) {
  document.documentElement.dataset.theme = theme;
}

// easeThemeChange marks the page as changing theme for a moment, so the
// colours ease instead of jumping (global.css; none under reduced motion).
export function easeThemeChange() {
  const root = document.documentElement;
  root.dataset.themeChanging = "";
  window.setTimeout(() => {
    delete root.dataset.themeChanging;
  }, THEME_CHANGE_MS);
}

function readSaved(): string | null {
  try {
    return localStorage.getItem(THEME_KEY);
  } catch {
    return null;
  }
}

function systemTheme(): Theme {
  return window.matchMedia(PREFERS_DARK).matches ? "dark" : "light";
}
