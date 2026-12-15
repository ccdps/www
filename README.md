# www: the CCDPS landing page

Source of <https://ccdps.plateau-de-saclay.net/>, the landing page of the
Centre de Calcul et de Données du Plateau de Saclay (CCDPS), accredited by the
DGRI. The service cards link to the `*.mesocentre.plateau-de-saclay.net` hosts,
set by `params.domain`. The visible title is `title` (fr) and
`languages.en.title` in `config/_default/hugo.toml`.

- Hugo **v0.167.0 extended** (needed for WebP encoding), pinned. No theme, no
  module, no external font, script or CDN.
- Bilingual: French at `/` (default), English at `/en/`. Strings are in
  `config/_default/hugo.toml`.
- The background is `assets/plateau-saclay.jpg` (2640x1592, JPEG quality 90).
  Hugo makes WebP and JPEG at 800, 1600 and 2400 px (`<picture>` + `srcset`);
  the source itself is never served.
- Image credit: IGN orthophoto from Géoportail, Licence Ouverte Etalab 2.0. It
  is one Markdown param per language, `credit`, in `config/_default/hugo.toml`.
  The repository licence covers the code, not this image.

- Logo and favicons (`static/favicon.*`, `static/apple-touch-icon.png`,
  `static/img/mark-*.svg`) are copied unchanged from the CCDPS brand kit,
  `kit/` in [ccdps/brand](https://github.com/ccdps/brand). Update them there
  first, then copy.
- `static/img/saml-logo-160.png` and `saml-logo-80.png` (same source) are the
  `mdui:Logo` images that the SAML metadata of
  `login.mesocentre.plateau-de-saclay.net` points to. Their URLs must stay
  stable: federations cache the metadata.

- The three service tiles carry a [Lucide](https://lucide.dev) icon (ISC licence,
  `assets/icons/LICENSE`): `key-round` (sign-in), `users` (collaborative
  editing), `git-branch` (forge). The SVG files are copied byte for byte from
  **lucide-static 1.75.0** (the release go-authn/bridge also pins; npm sha512
  `vtAnJzxo…LqKRw==`), by `tools/lucide-sync`, which refuses a tarball with any
  other digest: `cd tools/lucide-sync && go run . ../../assets/icons`. They are
  inlined by `layouts/partials/icon.html` (`aria-hidden`, `stroke="currentColor"`,
  so they follow the tile colour in both colour schemes): no request, no script.
  To add or change an icon, edit `Icons` in `tools/lucide-sync/main.go` and re-run
  (the output directory argument is required; downloads over 64 MiB or entries
  over 1 MiB are refused, not truncated).
- CI parses the built site with `tools/sitecheck` (golang.org/x/net/html) and
  fails if any page or CSS file loads a resource off-site: `src`, `srcset`,
  `poster`, `object data`, loading `<link href>`, and `url()`/`@import` in
  `<style>`, `style=""` and `.css` files (`a href` navigation is allowed). Run
  it by hand with `cd tools/sitecheck && go run . <built-dir>`. The Go tools
  need Go 1.26 (pinned in the workflow with `actions/setup-go`).

## Build

    hugo --minify --gc                        # production, into public/
    hugo --minify --gc --environment staging  # staging names

## Deploy

The page is served by Caddy from `/var/www/ccdps` (root:root, 0755). The Caddy
site block, with its strict CSP and HSTS, and the staging provisioning live in
the deployment repository, not here. Production: build, copy `public/` to
`/var/www/ccdps` keeping a `.previous`, `caddy validate`, `systemctl reload caddy`.
