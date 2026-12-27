# Attributions

Third-party material that is included in this repository or bundled into the dashboard. Packages
installed from the npm and Go registries carry their own license files.

## shadcn/ui

The components in `packages/ui` come from [shadcn/ui](https://ui.shadcn.com/), used under the
MIT License:

```text
MIT License

Copyright (c) 2023 shadcn

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## IM Fell English

The [IM Fell English](https://fonts.google.com/specimen/IM+Fell+English) typeface by Igino Marini
is bundled through the [`@fontsource/im-fell-english`](https://fontsource.org/fonts/im-fell-english)
npm package, under the [SIL Open Font License 1.1](https://openfontlicense.org/). The license text
ships in that package's `LICENSE` file. The documentation site serves its own copy of the font from
`docs/static/fonts/`, with the license text beside it.

## Inter

The [Inter](https://github.com/rsms/inter) typeface by The Inter Project Authors is bundled through
the [`@fontsource-variable/inter`](https://fontsource.org/fonts/inter) npm package, and copied to
`docs/static/fonts/` for the documentation site, under the
[SIL Open Font License 1.1](https://openfontlicense.org/). The license text ships beside the copy.

## Lotus Docs

The documentation site uses the [Lotus Docs](https://github.com/colinwilson/lotusdocs) theme. These
layouts in `docs/layouts/` are adapted from it, used under the MIT License, Copyright (c) 2023 Colin
Wilson:

- `_default/baseof.html`
- `docs/baseof.html`
- `docs/list.html`
- `partials/head.html`
- `partials/header.html`
- `partials/docs/head.html`
- `partials/docs/sidebar.html`
- `partials/docs/top-header.html`

The MIT permission notice and warranty disclaimer are the text reproduced under
[shadcn/ui](#shadcnui) above, with the copyright line `Copyright (c) 2023 Colin Wilson`.

## Tarot card paper

`src/assets/tarot-paper.webp` was generated procedurally for this project (noise rendered with NumPy
and Pillow). It has no third-party source.

## Logo and icons

The logo and icons were drawn for this project as vector artwork and have no third-party
source: `public/arcanum-logo.svg`, `public/arcanum-logo.png`, `public/apple-touch-icon.png`,
`public/favicon-16x16.png`, `public/favicon-32x32.png`, `public/favicon.ico`, and the copies
under `docs/` (`assets/arcanum-logo.png`, `static/arcanum-logo.png`,
`assets/images/logos/logo.png`). The wordmark in the docs copies is set in Noto Serif
(SIL Open Font License 1.1).
