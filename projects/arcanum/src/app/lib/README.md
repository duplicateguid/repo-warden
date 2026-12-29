# lib

Code without markup that ships with the dashboard: helpers, themes, fonts and control classes.

- **Belongs here:** plain functions and values that app code imports, with their tests, and the tests that guard themes and controls.
- **Does not:** components or providers. Code that only tests import goes in `src/testing/`, and code that only the Vite and Vitest configs import goes in `src/tooling/`.
- **Start at:** `themes.ts` for the colour themes and `controls.ts` for buttons and badges.
