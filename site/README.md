<!-- SPDX-License-Identifier: AGPL-3.0-only -->
<!-- Copyright (C) 2026 madarlevi -->

# KoliKaja website

Plain static site (no framework, no build step, no npm dependencies) published with GitHub Pages at
`https://madarlevi.github.io/kolikaja/`. The design and copy are specified in [`SPEC.md`](SPEC.md); that file
is the source of truth.

## Preview locally

```sh
python -m http.server -d site 8000
```

Then open `http://localhost:8000/` (Hungarian) and `http://localhost:8000/en/` (English). The pages
also work when opened directly from disk, because every path is relative.

## Where things live

- `index.html` (Hungarian) and `en/index.html` (English): same structure and section ids; edit both together.
  The install YAML inside `<code id="compose">` must equal the one in the root `README.md` ("Install (Docker)").
- `assets/site.css`: one stylesheet, colour tokens from `docs/DESIGN.md` 5.1 as CSS custom properties.
- `assets/site.js` (theme toggle, copy button) and `assets/theme-init.js` (sets the stored theme before paint).
- `assets/fonts/`: Inter variable woff2 files and their licence (`OFL.txt`).
- `assets/screenshots/`: real app screenshots with demo data; `assets/og.png`: Open Graph image (1200x630).
  Some crawlers ignore a relative `og:image`; an absolute URL may be needed later.
- `assets/favicon.svg` and the inline logo: placeholder mark until the maintainer provides a logo.
- `THIRD_PARTY.txt`: Inter (OFL) and Lucide (ISC) notices.

The strict Content Security Policy (meta tag) forbids inline scripts and styles and any external request, so
keep it that way: no `style=""` attributes, no inline `<script>`, no CDN.

## Deployment

A GitHub Actions workflow publishes the contents of this directory to GitHub Pages (workflow maintained
outside this directory).
