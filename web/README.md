# web

Static assets and default configuration embedded into the vitrine binary.

- `public/`: The compiled frontend (`css`, `js`, `images`), generated from
  [`frontend/`](../frontend) via `npm run build` and committed so Go builds do
  not require Node.js. Do not edit these folders manually; CI verifies that they
  match the frontend sources.
- `public/pdfjs/`: The bundled PDF.js viewer, a third-party release with a few
  local changes. It is not built from `frontend/` and CI does not compare it
  with the release; see [`frontend/README.md`](../frontend/README.md) for how to
  update it.
- `conf/`: Built-in `options.json`, `types.json`, and `l10n/` translations,
  derived from h5ai and adapted for vitrine. When passing a custom config
  directory with `-config`, `options.json` is deep-merged over these defaults
  (so you only need to specify overridden keys), `types.json` replaces the
  default definitions, and `l10n/*.json` files add or override individual
  languages.
