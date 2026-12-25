# vitrine frontend

vitrine's browser frontend consists of vanilla ES modules bundled with esbuild
(targeting ES2020) and LESS stylesheets. Use Node.js 26 LTS to match CI, or
Node.js 24.18 or later for local builds.

```sh
nvm use         # optional: selects Node.js 26 if you use nvm
npm ci
npm run lint    # ESLint + es-x: no built-ins newer than ES2020
npm test        # unit tests (scar + jsdom)
npm run build   # outputs to ../web/public, which is embedded into the Go binary
```

- `src/js/`: `scripts.js` is the main entry point; `pre.js` (browser feature
  checks) is prepended as a plain script. `highlight.js` is a second bundle, a
  worker that colors source code; it lists the languages and file names.
- `src/css/`: `styles.less`; `// @include` directives are expanded by
  `lib/include.js` before LESS compiles.
- `src/images/`: Icons, themes, and fallback images, copied verbatim.
- `../web/public/pdfjs/`: The self-hosted Mozilla PDF.js v6.5.438 legacy
  [release](https://github.com/mozilla/pdf.js/releases/tag/v6.5.438), embedded
  alongside the generated frontend. When updating, use the legacy distribution
  archive and omit source maps and the sample PDF. Carry forward the vitrine
  options in `webViewerLoad` of `web/viewer.mjs` and the title, same-origin
  `connect-src`, and `vitrine.css` link in `web/viewer.html`. Keep the included
  license files.
