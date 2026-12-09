# web

Static assets and default configuration embedded into the Vitrine binary.

- `public/`: The compiled frontend (`css`, `js`, `images`), generated from
  [`frontend/`](../frontend) via `npm run build` and committed so Go builds do
  not require Node.js. Do not edit this directory manually; CI verifies that it
  matches the frontend sources.
- `conf/`: Built-in `options.json`, `types.json`, and `l10n/` translations,
  derived from h5ai and adapted for Vitrine. When passing a custom config
  directory with `-config`, `options.json` is deep-merged over these defaults
  (so you only need to specify overridden keys), `types.json` replaces the
  default definitions, and `l10n/*.json` files add or override individual
  languages.
