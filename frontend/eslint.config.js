import { readdirSync } from "node:fs";
import js from "@eslint/js";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

// The layer rule (CODING_STANDARDS §11): imports point one way,
// lib ← api ← live ← features ← app, with components/ and hooks/ shared by
// features and app. Features never import each other: what two share moves
// down a layer. Test files are exempt (they wire parts together), but no
// production file imports @/test.
const LAYER_RULE_LEVEL = "error";
const tests = ["**/*.test.ts", "**/*.test.tsx", "src/test/**"];
const features = readdirSync(new URL("./src/features", import.meta.url), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name);

// Imports inside src/ use the @/ alias, never a relative path (§11), so the
// layer patterns above can't be bypassed.
const RELATIVE_IMPORT = "Import with the @/ alias, never ./ or ../ (CODING_STANDARDS §11).";

// layer forbids files from importing the listed top-level folders of src/.
function layer(files, forbidden, why) {
  return {
    files,
    ignores: tests,
    rules: {
      "no-restricted-imports": [
        LAYER_RULE_LEVEL,
        {
          patterns: [
            { regex: `^@/(${forbidden.join("|")})(/|$)`, message: why },
            { regex: "^\\.{1,2}/", message: RELATIVE_IMPORT },
          ],
        },
      ],
    },
  };
}

// featureRule forbids a feature from importing any other feature, app or tests.
function featureRule(feature) {
  return {
    files: [`src/features/${feature}/**`],
    ignores: tests,
    rules: {
      "no-restricted-imports": [
        LAYER_RULE_LEVEL,
        {
          patterns: [
            {
              regex: `^@/features/(?!${feature}/)`,
              message:
                "Features never import each other: move what they share down to live/, lib/, components/ or hooks/.",
            },
            {
              regex: "^@/(app|test)(/|$)",
              message: "A feature imports only lower layers, never app/ or tests.",
            },
            { regex: "^\\.{1,2}/", message: RELATIVE_IMPORT },
          ],
        },
      ],
    },
  };
}

const layerRules = [
  layer(
    ["src/lib/**"],
    ["api", "live", "features", "app", "components", "hooks", "test"],
    "lib/ is the bottom layer: it imports nothing else from src/.",
  ),
  layer(
    ["src/api/**"],
    ["live", "features", "app", "components", "hooks", "test"],
    "api/ imports only lib/.",
  ),
  layer(
    ["src/components/**", "src/hooks/**"],
    ["api", "live", "features", "app", "test"],
    "Shared components and hooks import only lib/ (and each other).",
  ),
  layer(
    ["src/live/**"],
    ["features", "app", "components", "hooks", "test"],
    "live/ imports only lib/ and api/.",
  ),
  ...features.map(featureRule),
  {
    files: tests,
    rules: {
      "no-restricted-imports": [
        LAYER_RULE_LEVEL,
        { patterns: [{ regex: "^\\.{1,2}/", message: RELATIVE_IMPORT }] },
      ],
    },
  },
  layer(["src/app/**", "src/main.tsx"], ["test"], "Production code never imports tests."),
];

export default tseslint.config(
  { ignores: ["dist"] },
  js.configs.recommended,
  ...tseslint.configs.strictTypeChecked,
  reactHooks.configs.flat.recommended,
  {
    languageOptions: {
      globals: globals.browser,
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
    rules: {
      "@typescript-eslint/no-explicit-any": "error",
    },
  },
  ...layerRules,
  { files: ["eslint.config.js"], ...tseslint.configs.disableTypeChecked },
);
