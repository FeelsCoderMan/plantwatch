import { createContext, useContext, useLayoutEffect, useState, type ReactNode } from "react";
import {
  applyTheme,
  easeThemeChange,
  initialTheme,
  saveTheme,
  type Theme,
} from "@/features/theme/theme";

type ThemeControls = { theme: Theme; toggle: () => void };

// Outside a provider (e.g. a component tested alone) the theme is light.
const ThemeContext = createContext<ThemeControls>({ theme: "light", toggle: () => undefined });

// ThemeProvider holds the page's theme: applied before the first paint,
// switched by toggle and remembered by the browser.
export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>(initialTheme);

  useLayoutEffect(() => {
    applyTheme(theme);
  }, [theme]);

  const toggle = () => {
    const next: Theme = theme === "dark" ? "light" : "dark";
    saveTheme(next);
    easeThemeChange();
    setTheme(next);
  };

  return <ThemeContext.Provider value={{ theme, toggle }}>{children}</ThemeContext.Provider>;
}

// useTheme returns the current theme and the way to switch it.
export function useTheme(): ThemeControls {
  return useContext(ThemeContext);
}
