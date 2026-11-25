import { SWITCH_LABEL } from "@/features/theme/constants";
import { useTheme } from "@/features/theme/ThemeProvider/ThemeProvider";
import styles from "@/features/theme/ThemeSwitch/ThemeSwitch.module.css";

// ThemeSwitch sits in the page's top-right corner on every screen: a slide
// switch with a sun on the left and a moon on the right; the knob rests on
// the theme in use, and a click moves it to the other side.
export function ThemeSwitch() {
  const { theme, toggle } = useTheme();
  const dark = theme === "dark";
  return (
    <button
      type="button"
      role="switch"
      aria-checked={dark}
      aria-label={SWITCH_LABEL}
      className={styles.switch}
      data-theme-on={theme}
      onClick={toggle}
    >
      <span className={styles.knob} aria-hidden="true" />
      <Sun />
      <Moon />
    </button>
  );
}

function Sun() {
  return (
    <svg className={styles.sun} viewBox="0 0 16 16" aria-hidden="true">
      <circle cx="8" cy="8" r="3" fill="currentColor" />
      <g stroke="currentColor" strokeWidth="1.5" strokeLinecap="round">
        <path d="M8 1v1.5M8 13.5V15M1 8h1.5M13.5 8H15M3 3l1 1M12 12l1 1M3 13l1-1M12 4l1-1" />
      </g>
    </svg>
  );
}

function Moon() {
  return (
    <svg className={styles.moon} viewBox="0 0 16 16" aria-hidden="true">
      <path d="M10.5 2a6 6 0 1 0 3.5 10A5 5 0 0 1 10.5 2Z" fill="currentColor" />
    </svg>
  );
}
