# vitrine frontend

Vitrine's browser frontend consists of vanilla ES modules bundled with esbuild
(targeting ES2020) and LESS stylesheets. Use Node.js 26 LTS to match CI, or
Node.js 24.18 or later for local builds.

```sh
nvm use         # optional: selects Node.js 26 if you use nvm
npm ci
npm run lint    # ESLint (including eslint-plugin-es-x: no built-ins newer than ES2020)
npm test        # unit tests (scar + jsdom)
npm run build   # outputs to ../web/public, which is embedded into the Go binary
```

- `src/js/`: `scripts.js` is the main entry point; `pre.js` (browser feature
  checks) is prepended as a plain script.
- `src/css/`: `styles.less`; `// @include` directives are expanded by
  `lib/include.js` before LESS compiles.
- `src/images/`: Icons, themes, and fallback images, copied verbatim.
