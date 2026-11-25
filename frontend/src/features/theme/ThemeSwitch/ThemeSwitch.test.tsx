import { cleanup, fireEvent, screen } from "@testing-library/react";
import { HttpResponse } from "msw";
import type { Theme } from "@/features/theme/theme";
import { renderApp, serveSession } from "@/test/panel";

// The theme: the system's preference until the operator picks one, which the
// browser then remembers. A stored value it doesn't recognise means light.
type ThemeCase = {
  name: string;
  systemDark: boolean;
  stored?: string; // plantwatch-theme before the page loads; absent = never chosen
  want: Theme;
};

const themeCases: ThemeCase[] = [
  { name: "a first visit on a light system is light", systemDark: false, want: "light" },
  { name: "a first visit on a dark system is dark", systemDark: true, want: "dark" },
  { name: "a saved choice beats the system", systemDark: true, stored: "light", want: "light" },
  {
    name: "a saved dark choice on a light system",
    systemDark: false,
    stored: "dark",
    want: "dark",
  },
  { name: "a corrupted saved value is light", systemDark: true, stored: "purple", want: "light" },
];

describe("Theme", () => {
  beforeEach(() => {
    localStorage.clear();
    serveSession([() => new HttpResponse(null, { status: 401 })]);
  });
  afterEach(() => {
    vi.restoreAllMocks();
    delete document.documentElement.dataset.theme;
  });

  it.each(themeCases)("$name", async ({ systemDark, stored, want }) => {
    systemPrefersDark(systemDark);
    if (stored !== undefined) {
      localStorage.setItem("plantwatch-theme", stored);
    }

    renderApp();

    await expectTheme(want);
  });

  it("the switcher flips the theme, and the choice survives a reload", async () => {
    systemPrefersDark(false);
    renderApp();
    await expectTheme("light");

    fireEvent.click(screen.getByRole("switch", { name: "Dark theme" }));
    await expectTheme("dark");

    cleanup(); // reload
    delete document.documentElement.dataset.theme;
    renderApp();
    await expectTheme("dark");
  });

  it("is offered on the sign-in screen", async () => {
    systemPrefersDark(false);
    renderApp();

    await screen.findByRole("button", { name: "Sign in" });
    expect(screen.getByRole("switch", { name: "Dark theme" })).toBeInTheDocument();
  });

  it("still follows the system and switches when the browser storage can't be used", async () => {
    systemPrefersDark(true);
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("storage blocked");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("storage blocked");
    });
    renderApp();
    await expectTheme("dark");

    fireEvent.click(screen.getByRole("switch", { name: "Dark theme" }));

    await expectTheme("light");
  });
});

// systemPrefersDark sets what the operating system asks for.
function systemPrefersDark(dark: boolean) {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: dark && query === "(prefers-color-scheme: dark)",
    media: query,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
  }));
}

// expectTheme checks the page's theme and that the switch shows it: on
// (knob on the moon) for dark, off (knob on the sun) for light.
async function expectTheme(want: Theme) {
  const toggle = await screen.findByRole("switch", { name: "Dark theme" });
  expect(toggle).toHaveAttribute("aria-checked", String(want === "dark"));
  expect(document.documentElement.dataset.theme).toBe(want);
}
