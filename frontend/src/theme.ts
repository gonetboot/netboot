// Theme preference, backed by Bootstrap 5.3's native data-bs-theme.
//
// Three states, not two. "auto" is the default and follows the operating
// system; "light" and "dark" are explicit choices that stop following it. A
// two-state toggle cannot express "match my system", which is what most people
// actually want and what they get before they touch anything.
//
// The same logic exists as an inline script in index.html, where it runs before
// the first paint. Keep the two in sync — this file owns it while the
// application is running, that one owns it before this file has loaded.

export type ThemePreference = "light" | "dark" | "auto";
export type ResolvedTheme = "light" | "dark";

export const THEME_STORAGE_KEY = "netboot-theme";

const META_COLORS: Record<ResolvedTheme, string> = {
  light: "#f8f9fa",
  dark: "#212529",
};

const prefersDark = () =>
  typeof window !== "undefined" && window.matchMedia("(prefers-color-scheme: dark)").matches;

export function getThemePreference(): ThemePreference {
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY);
    if (stored === "light" || stored === "dark" || stored === "auto") return stored;
  } catch {
    // Private browsing and "block site data" both throw on access rather than
    // returning null, so this cannot be a null check.
  }
  return "auto";
}

export function resolveTheme(preference: ThemePreference): ResolvedTheme {
  if (preference === "auto") return prefersDark() ? "dark" : "light";
  return preference;
}

export function setThemePreference(preference: ThemePreference): void {
  try {
    localStorage.setItem(THEME_STORAGE_KEY, preference);
  } catch {
    // Preference is not persisted, but the theme still applies for this page.
  }
  apply(preference);
}

function apply(preference: ThemePreference): void {
  const theme = resolveTheme(preference);
  document.documentElement.setAttribute("data-bs-theme", theme);
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", META_COLORS[theme]);
}

/** Applies the stored preference and keeps it in step with the system. */
export function initColorMode(): void {
  apply(getThemePreference());

  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    // Only while the preference is "auto": someone who has explicitly chosen
    // dark does not want it undone when their laptop switches at sunrise.
    if (getThemePreference() === "auto") apply("auto");
  });
}
