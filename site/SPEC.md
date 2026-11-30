<!-- SPDX-License-Identifier: AGPL-3.0-only -->
<!-- Copyright (C) 2026 madarlevi -->

# KoliKaja promotional website – design and content spec

Plain static HTML + CSS, published with GitHub Pages at `https://madarlevi.github.io/kolikaja/`.
Sources of truth: `docs/DESIGN.md` (tokens, typography, accessibility), `README.md` (install), `docs/DECISIONS.md`.
Use only the facts in this file. Never invent numbers, users, testimonials, partners, awards, contacts or store links.

## 1. Files and pages

```
site/index.html            hu, lang="hu"   (URL /kolikaja/)
site/en/index.html         en, lang="en"   (URL /kolikaja/en/)
site/assets/site.css       one stylesheet, tokens as CSS custom properties
site/assets/site.js        copy button + theme toggle (~40 lines, no dependencies)
site/assets/theme-init.js  tiny, loaded in <head> (not deferred) to set data-theme before paint
site/assets/fonts/         Inter variable woff2 (latin + latin-ext, needed for ő ű), OFL text next to it
site/assets/img/           screenshots (webp + png fallback not needed; webp only), og-image.png (1200x630), favicon.svg
```

Both pages have the same structure and section ids. Paths are relative (`assets/...`, `../assets/...`) so the site works
under `/kolikaja/`. Only absolute URLs: canonical, hreflang, `og:url`. No other pages (no blog, no 404 beyond GitHub's default).
Language switch: two plain links in the header, `HU | EN`, `hreflang`, `aria-current="true"` on the active one. No JS.

## 2. Visual direction

Own look, food/menu-poster feel; layout structure only is borrowed from typical self-hosted-project sites (hero with
primary action, alternating text/screenshot sections, install block, community section, footer).
No other project's name, colours, gradients, logo, copy or assets; no hint of affiliation.

- Tokens: exactly DESIGN §5.1, as `--bg --surface --raised --text --text-muted --accent --on-accent --focus --border-strong --rating-1..5`.
  Dark is the default `:root`; light under `:root[data-theme="light"]`. Without a stored choice and without JS: dark.
  Theme toggle (sun/moon icon button, `aria-label` "Világos/sötét téma" / "Light/dark theme", `aria-pressed`) stores `kk-theme` in localStorage.
- Type: Inter self-hosted, `font-display: swap`. Scale 12/14/16/20/24/32 plus hero 44 px desktop / 32 px phone. Body 16, line-height 1.5, headings 1.2, weight 700 for h1/h2, 600 h3. `font-variant-numeric: tabular-nums` on numbers.
- Shape: cards 16 px radius, buttons 12 px, chips full. 4 px spacing grid. Dark elevation by surface tones, no shadows. Max content width 1120 px; section padding 96 px desktop / 56 px phone.
- Menu-poster motifs (CSS only, no images): a "menu board" feel via a thin dotted leader line (`border-bottom: 2px dotted var(--border-strong)`) between a label and its number, used in the rating list; poster-style 3:4 screenshot frames are NOT used (screenshots keep their real aspect ratio) but get a 16 px radius and a 1 px `--border-strong`-at-40% outline. Accent `#FF8A3D` is the only brand colour; use it sparingly (primary button, links, small marks).
- Icons: Lucide, ISC licence, inline SVG, 24 viewBox, `stroke="currentColor"`, `stroke-width="2"`, `aria-hidden="true"`, `focusable="false"`. Use: `utensils` (logo/placeholder), `star` (rating), `thumbs-up`, `calendar-days`, `layout-dashboard` (admin), `plug` (integration), `smartphone`, `shield-check` (privacy), `server`, `languages`, `copy`, `check`, `github`-style mark is not in Lucide: use text link "GitHub" with `external-link` icon. Note Lucide ISC in `THIRD_PARTY.txt` in `site/` when icons are copied.
- Motion: 150-250 ms ease-out on hover/focus colour only. `@media (prefers-reduced-motion: reduce)` removes all transitions and smooth scrolling.

## 3. Logo (placeholder)

Wordmark: text "KoliKaja" in Inter 700, "Koli" in `--text`, "Kaja" in `--accent`, preceded by a small SVG mark: a rounded-square
(24 px, `--accent` fill) with a `--on-accent` Lucide `utensils` glyph. This is a **placeholder until the maintainer provides a logo (DESIGN §8)**;
keep it in one inline `<svg>` snippet plus `favicon.svg` so it is easy to replace. Header logo is a link to the page top (`<a href="./">`), `aria-label="KoliKaja"`.
No trademark claims on the page.

## 4. Document skeleton

```
<a class="skip" href="#main">Ugrás a tartalomra</a>         (en: Skip to content)
<header>  logo · nav (#funkciok, #telepites, #kozosseg; en ids #features, #install, #community) · HU|EN · theme toggle · GitHub link
<main id="main"> hero · rating · features (3 alternating rows) · admin · apps · install · community </main>
<footer>
```

Sections use `<section aria-labelledby>` with one `h2` each; single `h1` in the hero. Header is sticky on desktop only, static on phone;
nav collapses on phone to a horizontal scrollable row under the logo (no hamburger, no JS), each link at least 44 px high.

## 5. Sections: layout and copy

Desktop (>= 900 px): 12-column grid. Tablet 600-899: single column, images full width. Phone (360 px): single column,
16 px side padding, buttons full width, screenshots full width, no horizontal scroll. Alternating rows: text left/image right, then reversed; on phone always text first, image below.

### 5.1 Hero (`#top`)
Desktop: left column text and buttons, right column `today-desktop` large (rounded, slightly cropped at the right edge is NOT allowed: show it whole). Phone: text, buttons, then `today-phone`.
Buttons: primary (accent) "Telepítés" / "Install" -> `#telepites`/`#install`; secondary (outline) "Forráskód a GitHubon" / "Source on GitHub" -> `https://github.com/madarlevi/kolikaja`.
Under buttons a muted line: "Ingyenes, nyílt forráskódú (AGPL-3.0-only), a saját szervereden fut." / "Free, open source (AGPL-3.0-only), runs on your own server."

| | hu | en |
|---|---|---|
| eyebrow | Kollégiumi étlap, közösségi értékeléssel | Dormitory menus with community ratings |
| h1 | Mi van ma a menzán? Majd megmondja a kollégium. | What's for lunch? The dormitory will tell you. |
| lead | A KoliKaja megmutatja a mai és a heti étlapot, te pedig egy koppintással értékelheted az ételeket. Ingyenes, nyílt forráskódú, és a saját szervereden fut. | KoliKaja shows today's and this week's menu, and you rate each meal with one tap. Free, open source, and it runs on your own server. |
| caption | Demó adatokkal. | Demo data. |

### 5.2 Rating (`#ertekeles` / `#rating`) – the signature section
Layout: centred heading + intro, then a "menu board" list of the five labels: a full-width card (`--surface`), five rows, each row =
coloured number badge (token `rating-N` as badge background text-on-`--bg`... use `--bg` text on rating colour in dark and `#fff` in light; number always visible, never colour alone), the label text (20 px), and a dotted leader line to a one-word hint is NOT used; keep rows simple. Labels are exact, as `<ol>` items, never translated in the Hungarian page, and in the English page too the **Hungarian label stays the primary text**, with the English meaning in muted text below it.
On phone rows stack the same way (badge + text, text wraps). Right of the list on desktop (below on phone): `meal-desktop` (`meal-phone` on phone).

| | hu | en |
|---|---|---|
| h2 | Öt fokozat, egy koppintás | Five steps, one tap |
| intro | Nincs űrlap, nincs megerősítő ablak: koppintasz, és kész. Ha meggondolod magad, visszavonhatod. | No form, no confirm dialog: tap and you're done. Changed your mind? Undo it. |
| 1 | Le se menj | *Le se menj* – "Don't even go." |
| 2 | Ha nem vagy éhenhalás szélén, hagyd | *Ha nem vagy éhenhalás szélén, hagyd* – "Skip it unless you're starving." |
| 3 | Ehető, ha nincs más | *Ehető, ha nincs más* – "Edible, if there's nothing else." |
| 4 | Amúgy eskü nem olyan szar | *Amúgy eskü nem olyan szar* – "Honestly, not that bad." |
| 5 | Már határozottan ehetőnek nevezhető | *Már határozottan ehetőnek nevezhető* – "Can definitely be called edible." |
| note | A közösség átlaga mindig látszik, mellette azzal, hogy hányan értékeltek. Ajánlhatod vagy lebeszélhetsz egy ételt. | The community average is always shown together with the number of ratings. You can also recommend or not recommend a meal. |

### 5.3 Features (`#funkciok` / `#features`) – three alternating rows (icon + h3 + 2-3 sentences + 3 short bullet points max)
Row A (text left): h3 with `calendar-days`; image `today-desktop`'s sibling is not reused, use `week-desktop`.
Row B (text right): `star`; image `meal-desktop` is used in 5.2, so use `today-phone` here (phone-frame-free, max-width 320 px, centred).
Row C (text left): `server`/`shield-check` privacy; no screenshot, a three-item icon list instead (cards, `--surface`).

| Row | hu | en |
|---|---|---|
| A h3 | Ma és az egész hét | Today and the whole week |
| A text | Nyisd meg, és már látod a mai étlapot. Egy lépéssel odébb ott a heti nézet is. Több kollégiumot is követhetsz egy szerveren. | Open it and today's menu is right there. The weekly view is one step away. One server can host several dormitories. |
| A bullets | Mai és heti étlap / Kollégiumonként külön étlap és közösség / Magyar és angol felület, sötét és világos téma | Today's and weekly menu / A separate menu and community per dormitory / Hungarian and English interface, dark and light theme |
| A caption | Heti étlap. Demó adatokkal. | Weekly menu. Demo data. |
| B h3 | Számok, amiben megbízhatsz | Numbers you can trust |
| B text | Minden ételnél látod a közösség átlagát és azt is, hány értékelésből jön ki. Szám nélkül sosem mutatunk átlagot. | Every meal shows the community average and how many ratings it is based on. We never show an average without its count. |
| B bullets | Átlag és értékelések száma / Ajánlom, nem ajánlom / Egy koppintásos értékelés | Average and number of ratings / Recommend, not recommend / One-tap rating |
| B caption | Mai étlap telefonon. Demó adatokkal. | Today's menu on a phone. Demo data. |
| C h3 | A te szervered, a te adataid | Your server, your data |
| C text | Nincs telemetria, nincs követés; minden adat a te szervereden marad. Külső szolgáltatás csak az üzemeltető által bekapcsolt Unsplash-fotóknál (T-69). | No telemetry, no tracking; all data stays on your own server. An outside service is used only for Unsplash photos when the operator turns them on (T-69). |
| C cards | `server` Saját szerver: egyetlen Docker-konténer és egy adatbázis. / `shield-check` Nincs követés: semmit nem küldünk máshová. / `languages` Magyarul először: a felület magyar, angolul is elérhető. | `server` Your own server: one Docker container and a database. / `shield-check` No tracking: nothing is sent anywhere else. / `languages` Hungarian first: the interface is Hungarian, English is available. |

### 5.4 Administration (`#kollegium-admin` / `#admin`) – image row, text right
Image `admin-menu-desktop` left, text right (phone: text first). Then a 2x3 (phone 1x6) grid of small chips/cards with icons.

| | hu | en |
|---|---|---|
| h2 | Kollégiumi adminfelület | A dormitory admin panel |
| text | Az étlapot a böngészőben is szerkesztheted. A tagokat, szerepköröket és meghívókódokat is itt kezeled. | Edit the menu right in the browser. Manage members, roles and invitation codes in the same place. |
| items | Heti étlap-szerkesztő / Kategóriák / Tagok és szerepkörök / Meghívókódok / API-kulcsok / Beállítások | Weekly menu editor / Categories / Members and roles / Invitation codes / API keys / Settings |
| integration h3 | Az étlap magától megérkezhet | The menu can arrive by itself |
| integration text | Ha a kollégium étlapkészítő programja tud HTTP-t, a hét étlapját beküldheti a KoliKaja menü-integrációs API-jának. API-kulccsal, kézi munka nélkül. | If the dormitory's menu software can speak HTTP, it can push the week to KoliKaja's menu integration API with an API key, no manual work. |
| link | Integrációs útmutató -> `https://github.com/madarlevi/kolikaja/blob/main/docs/integration/menu-api.md` | Integration guide -> same URL |
| caption | Heti étlap-szerkesztő. Demó adatokkal. | Weekly menu editor. Demo data. |

### 5.5 Apps (`#appok` / `#apps`)
Three equal cards (phone: stacked): `Web`, `Android`, `iOS`, each with `smartphone`/globe-free icon (use `layout-dashboard` for web) and a status chip.
Do NOT show store badges and do NOT claim Play Store or App Store. Android links to the repository only.

| Card | hu | en |
|---|---|---|
| h2 | Böngészőben és telefonon | In the browser and on your phone |
| Web | **Webalkalmazás.** A telepített szerver címén azonnal használható. Chip: Elérhető | **Web app.** Works right away at your server's address. Chip: Available |
| Android | **Android.** Teszt- és hibakereső (debug) buildek jelenleg a GitHub Actionsből tölthetők le, áruházi kiadás nincs. Link: "Android-repó" -> `https://github.com/madarlevi/kolikaja-android`. Chip: Tesztverzió | **Android.** Debug and test builds can be downloaded from GitHub Actions for now; there is no store release. Link: "Android repository". Chip: Test builds |
| iOS | **iOS.** Fejlesztés alatt, még nincs letölthető app. Link: "iOS-repó" -> `https://github.com/madarlevi/kolikaja-ios`. Chip: Fejlesztés alatt | **iOS.** In development, no downloadable app yet. Link: "iOS repository". Chip: In development |
| status note | A KoliKaja korai előzetes (0.x) verzió, még nem éles használatra való. | KoliKaja is an early preview (0.x) and not ready for production use yet. |

The status note is mandatory (it is in the README) and sits as a muted `--raised` banner under the cards, with an `info` icon.

### 5.6 Install (`#telepites` / `#install`)
Layout: h2 + intro; three numbered steps in a row on desktop (stacked on phone), numbers as large accent numerals; below, a full-width code block
card with a header bar (file name `docker-compose.yml`, copy button) and the YAML. Below the code, two small notes, then the setup screenshot.
Final row: `setup-desktop` right, note text left (phone: text first).

| | hu | en |
|---|---|---|
| h2 | Telepítés öt perc alatt | Install in a few minutes |
| intro | Egy fájl, egy parancs. Kell hozzá Docker a Compose beépülővel (Docker Desktop, vagy Docker Engine Linuxon). A kép `linux/amd64` és `linux/arm64` architektúrára is elkészül, például Raspberry Pi 4/5-re, így semmit nem kell építened. | One file, one command. You need Docker with the Compose plugin (Docker Desktop, or Docker Engine on Linux). The image is built for `linux/amd64` and `linux/arm64`, for example a Raspberry Pi 4/5, so there is nothing to build. |
| step 1 | **Mentsd el** az alábbi fájlt `docker-compose.yml` néven egy új mappába. | **Save** the file below as `docker-compose.yml` in a new folder. |
| step 2 | **Indítsd el** a mappában: `docker compose up -d` | **Start it** in that folder: `docker compose up -d` |
| step 3 | **Nyisd meg** a `http://localhost:8080` címet, és hozd létre az adminisztrátori fiókot a böngészőben. | **Open** `http://localhost:8080` and create the administrator account in the browser. |
| copy button | Másolás -> after click "Másolva" (2 s, `aria-live="polite"` status) | Copy -> "Copied" |
| note 1 | A fiókot hozd létre rögtön az első indítás után, mielőtt megosztanád a címet: amíg nincs adminisztrátor, bárki létrehozhatja, aki elsőként megnyitja. Internetről elérhető gépen előbb `- 127.0.0.1:8080:8080` legyen a port. | Create the account right after the first start, before you share the address: until it exists, whoever opens the app first can create it. On a host reachable from the internet, publish the port as `- 127.0.0.1:8080:8080` first. |
| note 2 | Ezután hozd létre a kollégiumot a webalkalmazásban (Kollégiumok -> Új kollégium), és hívd meg a többieket. A teljes útmutató a README-ben van. | Then create your dormitory in the web app (Kollégiumok -> Új kollégium) and invite people. The full guide is in the README. |
| link | Teljes telepítési útmutató -> `https://github.com/madarlevi/kolikaja#install-docker` | Full install guide -> same URL |
| setup caption | Az első indítás: az adminisztrátori fiók létrehozása. Demó adatokkal. | First start: creating the administrator account. Demo data. |

Code block: `<pre><code id="compose">` with this YAML, verbatim from README (do not reformat, do not add `<span>` highlighting that breaks copy;
the copy button copies `textContent` of `#compose` via `navigator.clipboard.writeText`, fallback: select the text). Horizontal scroll inside the block on phone
(`overflow-x:auto`, `tabindex="0"`, `role="region"`, `aria-label="docker-compose.yml"`), `font: 14px/1.5 ui-monospace, monospace`, no wrapping.

```yaml
services:
  kolikaja:
    image: ghcr.io/madarlevi/kolikaja:latest
    container_name: kolikaja
    environment:
      - TZ=Europe/Budapest
      # - PUBLIC_BASE_URL=https://kolikaja.example.org  #optional: the public https address behind a reverse proxy
    volumes:
      - kolikaja-data:/data
      - kolikaja-db-socket:/run/postgresql
    ports:
      - 8080:8080
    depends_on:
      kolikaja-db:
        condition: service_healthy
    restart: unless-stopped

  kolikaja-db:
    image: postgres:17-alpine
    container_name: kolikaja-db
    environment:
      - POSTGRES_USER=kolikaja
      - POSTGRES_HOST_AUTH_METHOD=trust
    command: postgres -c listen_addresses=
    network_mode: none
    volumes:
      - kolikaja-db:/var/lib/postgresql/data
      - kolikaja-db-socket:/var/run/postgresql
    healthcheck:
      test: ["CMD", "pg_isready", "-U", "kolikaja"]
      interval: 5s
      timeout: 5s
      retries: 30
    restart: unless-stopped

volumes:
  kolikaja-data:
  kolikaja-db:
  kolikaja-db-socket:
```

If the README YAML has changed when the site is built, the README wins: copy it again.

### 5.7 Community and open source (`#kozosseg` / `#community`)
Centred, narrow (680 px). Three link cards (phone: stacked): Source code, Report an issue / ideas, Licence. No counters, no star counts, no contributor lists.

| | hu | en |
|---|---|---|
| h2 | Nyílt forráskód | Open source |
| text | A KoliKaja szabad szoftver, a GNU AGPL-3.0-only licenc alatt. Nézd meg a kódot, javasolj újdonságot, vagy hibát jelents be. Minden segítség jól jön. | KoliKaja is free software under the GNU AGPL-3.0-only licence. Read the code, suggest a feature, or report a bug. All help is welcome. |
| card 1 | Forráskód -> `https://github.com/madarlevi/kolikaja` | Source code -> same |
| card 2 | Hibák és ötletek -> `https://github.com/madarlevi/kolikaja/issues` | Issues and ideas -> same |
| card 3 | Licenc -> `https://github.com/madarlevi/kolikaja/blob/main/LICENSE` | Licence -> same |

### 5.8 Footer
`--surface` background, three columns desktop (stacked phone): wordmark + one line; links (Source, Android repo, iOS repo, Issues, Licence); legal.

| | hu | en |
|---|---|---|
| line | Kollégiumi étlap és közösségi értékelés, saját szerveren. | Dormitory menus and community ratings, on your own server. |
| legal 1 | © 2026 madarlevi. Licenc: GNU AGPL-3.0-only. | © 2026 madarlevi. Licence: GNU AGPL-3.0-only. |
| legal 2 | A program használata kockázatodra történik, garancia nélkül. Az allergéninformációt mindig ellenőrizd az étkeztetővel. | The software comes with no warranty. Always verify allergen information with the food provider. |
| legal 3 | A demó képernyőképek kitalált adatokat mutatnak. | The demo screenshots show made-up data. |

No contact e-mail, address or company name. No cookie banner (no cookies, no tracking: say nothing).

## 6. Screenshots

All real app screenshots with demo data (Demó Kollégium), dark theme, exported as webp, no device frames, no cropping that hides UI. Provide
`width`/`height` attributes on every `<img>` (no layout shift); `loading="lazy"` except the hero image (`fetchpriority="high"`). Use `<picture>` only if
two sizes are supplied (1x ≈ 960 px, 2x ≈ 1920 px via `srcset`); otherwise a single file. Each is wrapped in `<figure>` with a visible `<figcaption>` (the captions above).

| File | Placement | Alt (hu) | Alt (en) |
|---|---|---|---|
| `today-desktop` | hero (desktop/tablet) | A KoliKaja kezdőlapja: a mai étlap ételkártyái átlagos értékeléssel és az értékelések számával. | KoliKaja home page: today's meal cards with average rating and number of ratings. |
| `today-phone` | hero (phone), feature row B | A mai étlap telefonon, két oszlopos ételkártyákkal. | Today's menu on a phone, with two-column meal cards. |
| `meal-desktop` | rating section (desktop) | Egy étel részletei: az öt fokozatú értékelés, a közösségi átlag és az ajánlások. | Meal details: the five-step rating, the community average and recommendations. |
| `meal-phone` | rating section (phone) | Egy étel részletei telefonon, az értékelősávval. | Meal details on a phone, with the rating bar. |
| `week-desktop` | feature row A | A heti étlap napválasztóval és az ételek kompakt listájával. | The weekly menu with a day selector and a compact list of meals. |
| `admin-menu-desktop` | administration | A kollégiumi adminfelület heti étlap-szerkesztője. | The dormitory admin panel's weekly menu editor. |
| `setup-desktop` | install | Az első indítás oldala, ahol az adminisztrátori fiók létrehozható. | The first-start page where the administrator account is created. |

Hero swap between desktop/phone images: show both in HTML, hide one with CSS (`display:none` on the other via a 600 px media query); the hidden one uses `loading="lazy"`. Same pattern in the rating section. Do not duplicate screen-reader output: hidden image is `display:none`.
Images are copied into `site/assets/img/` by the implementer from the maintainer's screenshots; if a file is missing, stop and report it, never substitute stock or mock images.

## 7. Accessibility

- Skip link first in the DOM, visible on focus. One `h1`, ordered headings, landmarks `header`, `nav aria-label`, `main`, `footer`.
- Focus: 2 px `--focus` outline, 2 px offset, on all interactive elements, never removed; `:focus-visible` only for mouse suppression is not allowed, keep `:focus-visible` for all.
- Contrast: only token pairs from DESIGN §5.1 (text on bg/surface/raised, `--on-accent` on `--accent`). Muted text only `--text-muted`. Links underlined in running text.
- Targets at least 44 x 44 px (header links, theme toggle, copy button, nav on phone).
- `prefers-reduced-motion` handled (see §2). Text resizes to 200 % without loss: no fixed heights, use `rem`/`clamp`.
- `<html lang>`; Hungarian words inside the English page (the rating labels) get `lang="hu"`. External links: `rel="noopener"`, and the visible text says GitHub; no "opens in new tab" targets (do not use `target="_blank"`).
- Rating badges: number text always present; list is `<ol>`. Code block focusable and labelled. Copy status via `aria-live`. Icons decorative (`aria-hidden`).
- Images: alt texts as in §6; decorative marks `alt=""`/`aria-hidden`.

## 8. Performance and privacy

- No framework, no build step, no web fonts from a CDN, no analytics, no external requests of any kind (also no GitHub badges, no shields.io images). The only network traffic is same-origin files.
- JS only: `theme-init.js` (sets `data-theme` from localStorage in `<head>`), `site.js` (`defer`: theme toggle, copy button). Page works fully with JS off (copy button hidden via `[hidden]` that JS removes; theme stays dark).
- Preload only the Inter latin woff2 (`rel="preload" as="font" type="font/woff2" crossorigin`). Target: HTML < 30 KB, CSS < 25 KB, each screenshot < 150 KB, total transfer < 1 MB for the hero view.
- No inline `style=""` and no inline `<script>` (so the CSP stays strict).
- CSP meta, first in `<head>` after charset:
  `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'none'; base-uri 'none'; form-action 'none'">`
  (inline SVG elements need nothing extra; `frame-ancestors` is not possible in a meta tag, do not add it).
- `<meta name="color-scheme" content="dark light">`, `<meta name="theme-color" content="#0E1116">`, `<meta name="referrer" content="no-referrer">`? Not needed; links to GitHub use plain `rel="noopener"`.

## 9. SEO

| Tag | hu (`/kolikaja/`) | en (`/kolikaja/en/`) |
|---|---|---|
| `<title>` | KoliKaja – kollégiumi étlap és közösségi értékelés | KoliKaja – dormitory menus and community ratings |
| description | Ingyenes, nyílt forráskódú, saját szerveren futó kollégiumi étlap: mai és heti menü, egykoppintásos értékelés, közösségi átlag. | A free, open source, self-hosted dormitory menu: today's and weekly menu, one-tap ratings, community averages. |
| `og:title` | same as title | same as title |
| `og:description` | same as description | same as description |
| `og:type` | website | website |
| `og:locale` | hu_HU (+ `og:locale:alternate` en_US) | en_US (+ alternate hu_HU) |
| `og:url` | `https://madarlevi.github.io/kolikaja/` | `https://madarlevi.github.io/kolikaja/en/` |
| `og:image` | `assets/img/og-image.png` (relative, as requested; 1200x630, wordmark + `today-desktop` crop, dark) | `../assets/img/og-image.png` |
| `og:image:alt` | "A KoliKaja kezdőlapja demó adatokkal." | "KoliKaja home page with demo data." |
| `twitter:card` | summary_large_image | summary_large_image |
| canonical | `https://madarlevi.github.io/kolikaja/` | `https://madarlevi.github.io/kolikaja/en/` |

Both pages carry the same three alternates:
`<link rel="alternate" hreflang="hu" href="https://madarlevi.github.io/kolikaja/">`, `hreflang="en"` -> `.../en/`, `hreflang="x-default"` -> `.../kolikaja/`.
Note for the implementer: some crawlers ignore relative `og:image`; mention in the report that an absolute URL may be needed later.
Also: `<link rel="icon" href="assets/img/favicon.svg" type="image/svg+xml">`, a `robots.txt` is not needed, a `sitemap.xml` is optional (two URLs).
Add JSON-LD? No (inline script is blocked by the CSP).

## 10. Do and do not

- Do keep copy short and friendly, use the exact Hungarian rating labels in `<ol>` items, say "demó adatok" under every screenshot.
- Do not claim: store availability, production readiness, user counts, performance numbers, security certifications or legal compliance.
- Do not write: "Jellyfin", "Plex", "Trakt", or any comparison with other products; no stock photos; no emoji.
- Hungarian typography: non-breaking space between number and unit, correct `ő`/`ű`, quotation marks „…”.

## 11. Acceptance checklist for the implementer

1. Both pages render identically in structure; every id exists in both; language switch links to the other page.
2. 360 px: no horizontal scroll (except inside the code block), all targets at least 44 px.
3. Light and dark theme both readable, toggle persists, no flash on load.
4. Copy button copies exactly the README YAML; works with JS disabled as visible plain text.
5. No network request to any other origin (check in the browser network panel), no CSP violations in the console.
6. Lighthouse accessibility and SEO checks pass without errors, if available; otherwise state "not verified".
7. Never report anything as verified that was not run.
