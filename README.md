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
- CI parses the built site with `tools/sitecheck` (golang.org/x/net/html), an
  allowlist: in every `.html`/`.htm`/`.svg` file, EVERY attribute of EVERY
  element (any namespace, `xlink:href` included) that names a scheme or a `//`
  host is refused (after stripping C0 controls and spaces, tabs and newlines),
  except navigation: `a[href]` and `link[href]` whose rel is only `canonical`
  and/or `alternate` (and `xmlns` declarations). Also refused: `<base>`,
  `srcdoc`, `<script>` (the CSP forbids scripts), `meta refresh` unless the URL
  the HTML Standard's "shared declarative refresh steps" yield is a path of
  this site (Hugo's `/fr/` alias, `layouts/alias.html`), and `data:` anywhere
  but `img`, `source` and SVG `image`. `<noscript>` content is scanned.
  `srcset`, `imagesrcset` and `ping` are split into their URLs. `.css` files,
  `<style>`, `style=""` and any attribute holding `url()` (SVG `fill`,
  `filter`, `mask`...) are tokenized as CSS Syntax Level 3 section 4 does
  (escapes consumed inside the tokens) and every string and url token
  (`url()`, `src()`, `image-set()`, `@import`) is judged, a malformed `url()`
  being refused (`data:` allowed there); every string of a `.webmanifest` is
  checked.
  `go run . home <built-dir>` checks the fr and en home pages: no `eyebrow`
  element, and the label links only the acronym "DGRI" to its ministry page
  (the `label` param is Markdown, like `credit`).
  Run it by hand with `cd tools/sitecheck && go run . <built-dir>`. The Go tools
  need Go 1.26 (pinned in the workflow with `actions/setup-go`).

## Build

    hugo --minify --gc                        # production, into public/
    hugo --minify --gc --environment staging  # staging names

## Deploy

The page is served by Caddy from `/var/www/ccdps` (root:root, 0755). The Caddy
site block, with its strict CSP and HSTS, and the staging provisioning live in
the deployment repository, not here. Production: build, copy `public/` to
`/var/www/ccdps` keeping a `.previous`, `caddy validate`, `systemctl reload caddy`.
