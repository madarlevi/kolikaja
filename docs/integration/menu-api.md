<!-- SPDX-License-Identifier: AGPL-3.0-only -->
<!-- Copyright (C) 2026 madarlevi -->

# Menu integration API

This guide is for developers of a **menu application**: the program that knows the dormitory's
weekly menu (for example the kitchen's planning tool) and sends it to a KoliKaja server. It is
the normal way menus get into KoliKaja. Administrators can still correct menus by hand in the
web app (**Kezelés → Heti menü**).

The authoritative contract is [`docs/api/openapi.yaml`](../api/openapi.yaml), operation
`importMenus`. Each release also attaches it as `openapi-vX.Y.Z.yaml`. This guide explains how to use it.

- One request sends up to 31 menus, for example a whole week, all-or-nothing.
- The import is **idempotent**: sending the same week again updates it and creates no duplicates.
- Ratings that members already gave to unchanged dishes are kept.

## 1. Get an API key

1. A dormitory **administrator** signs in to the web app and opens **Kezelés → API-kulcsok**
   (Manage → API keys).
2. **Új API-kulcs** (new key): give it a name (for example "Menükezelő szerver"), select the
   `menus:write` permission and an expiry (at most 730 days).
3. The full key is shown **once**. Store it in the menu application's secret store (environment
   variable, secret manager). It looks like this:

   ```
   kk_<12-character id>_<secret>   (shown once; copy it into your secret store)
   ```

The same page shows the import URL with the dormitory ID filled in.

Rules for keys:

- A key works **only for the dormitory it was created in**. A request for another dormitory
  returns `404`, exactly as if that dormitory did not exist.
- A key can call only the operations its permissions (scopes) allow:

  | Scope | Allows |
  |-------|--------|
  | `menus:write` | `importMenus`, and creating, changing and deleting menus, meals and meal categories. It includes reading. |
  | `menus:read` | Reading menus (`/menus`, `/menus/today`, `/menus/week`, `/menus/{id}`), meals and categories. |
  | `stats:read` | Reading meal statistics (`/meals/{id}/stats`). |

  A key cannot rate meals, read members, invitations or user data, or manage keys. Those calls
  return `403`.
- Never put a key into a mobile app, the web app or a public repository. Use it only from a
  server.
- Keys expire. Before a key expires, create a new one, switch the application to it, then revoke
  the old one (**Visszavonás**). A revoked or expired key gets `401` immediately.
- If the administrator who created a key loses the administrator role or leaves the dormitory,
  their keys are revoked automatically.

## 2. The request

```
POST {base}/api/v1/dormitories/{dormitoryId}/menus/import
X-API-Key: <your API key>
Content-Type: application/json
```

`{base}` is the public address of the KoliKaja server, for example `https://menza.example.org`.
Always use HTTPS on public servers. Send only the `X-API-Key` header for authentication: no
`Authorization` header and no cookies (`400 ambiguous_credentials` otherwise).

### Body

```json
{
  "menus": [
    {
      "menu_date": "2026-12-07",
      "meal_period": "lunch",
      "title": "Hétfő",
      "note": "A desszert laktózmentes is kérhető.",
      "status": "published",
      "meals": [
        { "name": "Gulyásleves", "category": "Leves", "allergens": ["celery"] },
        { "name": "Rántott csirkemell rizzsel", "category": "A menü",
          "description": "Uborkasalátával", "allergens": ["gluten", "eggs", "milk"] },
        { "name": "Zöldséges rakott tészta", "category": "B menü", "allergens": null,
          "allergen_note": "Az allergénadatokat a konyha még nem küldte meg." },
        { "name": "Túrós palacsinta", "category": "Desszert", "allergens": ["gluten", "eggs", "milk"] }
      ]
    },
    {
      "menu_date": "2026-12-08",
      "meals": [
        { "name": "Lencsefőzelék sült kolbásszal", "category": "A menü", "allergens": ["mustard"] }
      ]
    }
  ]
}
```

#### `menus[]`: 1 to 31 items

| Field | Type | Required | Rules |
|-------|------|----------|-------|
| `menu_date` | string `YYYY-MM-DD` | yes | The serving day, in the **dormitory's time zone** (default `Europe/Budapest`). |
| `meal_period` | string | no, default `lunch` | `breakfast`, `lunch`, `dinner` or `all_day`. |
| `title` | string or null | no | 1–100 characters. `null` or absent clears the title on update. |
| `note` | string or null | no | Up to 1000 characters. |
| `status` | string | no, default `published` | `published`: members see it immediately. `draft`: only moderators and administrators see it (useful for testing). |
| `meals` | array | yes | 0–30 meals: the **complete** list of this menu (see section 3). |

A `menu_date` + `meal_period` pair may appear only once per request.

#### `meals[]`

| Field | Type | Required | Rules |
|-------|------|----------|-------|
| `name` | string | yes | 1–150 characters. Unique within the menu, compared without regard to case. This is the meal's identity (section 3). |
| `description` | string or null | no | Up to 1000 characters. |
| `category` | string or null | no | 1–50 characters, for example `Leves`, `A menü`. A missing category is created in the dormitory automatically. Names are matched without regard to case. |
| `allergens` | array or null | no | `null` or absent: **unknown** (members see "no data"). `[]`: declared free of the 14 groups. Otherwise a list of codes from the table below, no duplicates. |
| `allergen_note` | string or null | no | Up to 300 characters, for example "may contain traces of nuts". |
| `position` | integer | no | 0–1000, display order. Defaults to the index in `meals`. |

Allergen codes (the 14 groups of EU Regulation 1169/2011, Annex II):

| Code | Hungarian | Code | Hungarian |
|------|-----------|------|-----------|
| `gluten` | Glutén | `celery` | Zeller |
| `crustaceans` | Rákfélék | `mustard` | Mustár |
| `eggs` | Tojás | `sesame` | Szezámmag |
| `fish` | Hal | `sulphites` | Kén-dioxid és szulfitok |
| `peanuts` | Földimogyoró | `lupin` | Csillagfürt |
| `soybeans` | Szója | `molluscs` | Puhatestűek |
| `milk` | Tej | `tree_nuts` | Diófélék |

Members see a notice that allergen data comes from the dormitory and must be checked with the
kitchen. Send what the kitchen declares, and `null` when you do not know.

Unknown fields anywhere in the body are rejected (`400`), so typos do not get lost silently. The
body may be at most 256 KiB.

## 3. What the import does

The whole request runs in **one database transaction**. Either every menu is saved or, on any
error, none is.

For each item, the menu is identified by **`menu_date` + `meal_period`**:

- **No such menu yet:** it is created with the given meals. Outcome `created`.
- **The menu exists:** title, note and status are replaced, then its meals are synchronised with
  the `meals` list. Outcome `updated`.
  - A meal whose name matches an existing meal (ignoring case) is **updated in place**. Its ID,
    ratings, recommendations and photos are kept. The name's spelling is taken from the request.
  - A name that does not exist yet is **added**.
  - An existing meal that is **not in the list is removed** from the menu. Its ratings stay in the
    database but are no longer shown.
- Menus of other days are never touched. To remove a whole menu, an administrator deletes it in
  the web app, or the application calls `DELETE /dormitories/{id}/menus/{menuId}`.

Renaming a dish therefore counts as "remove the old one, add a new one", and the new one starts
without ratings. Keep names stable, and change only the description, when the dish is the same.

Recommended pattern: once a day, or whenever the plan changes, send the full current week (or the
next two weeks). Repeating a request is always safe.

## 4. The response

`200 OK`:

```json
{
  "data": [
    { "menu_id": "0193a1d2-…", "menu_date": "2026-12-07", "meal_period": "lunch",
      "outcome": "created", "meals_created": 4, "meals_updated": 0, "meals_removed": 0 },
    { "menu_id": "0193a1d2-…", "menu_date": "2026-12-08", "meal_period": "lunch",
      "outcome": "updated", "meals_created": 0, "meals_updated": 1, "meals_removed": 1 }
  ]
}
```

Items are in the order of the request. Each import is recorded in the dormitory's audit log
(`menu.imported`, actor: the API key).

## 5. Errors

Every error has the same envelope. It never contains stack traces or SQL:

```json
{
  "error": {
    "code": "validation_failed",
    "message": "Some fields are invalid.",
    "details": [ { "field": "menus[0].meals[2].name", "reason": "duplicate" } ],
    "request_id": "01J…"
  }
}
```

| Status | `code` | Meaning | What to do |
|--------|--------|---------|------------|
| 400 | `bad_request` | Malformed JSON, wrong types or unknown fields. | Fix the request; do not retry unchanged. |
| 400 | `ambiguous_credentials` | `X-API-Key` together with `Authorization` or cookies. | Send only `X-API-Key`. |
| 401 | `unauthenticated` | Missing, wrong, expired or revoked key. | Check the key; ask an administrator for a new one. |
| 403 | `forbidden` | The key lacks `menus:write`. | Create a key with `menus:write`. |
| 404 | `not_found` | Wrong dormitory ID, or a dormitory the key does not belong to. | Check the URL. |
| 413 | `payload_too_large` | Body over 256 KiB. | Send fewer days per request. |
| 422 | `validation_failed` | A rule in section 2 is broken; `details[].field` points to the field. Nothing was saved. | Fix the data. |
| 429 | `rate_limited` | Too many requests. | Wait the number of seconds in the `Retry-After` header. |
| 503 | `service_unavailable` | The server is starting or the database is unavailable. | Retry later with back-off. |
| 500 | `internal_error` | Unexpected server error. | Retry later; report the `request_id` to the operator. |

Validation reasons (`details[].reason`) include `required`, `too_short`, `too_long`,
`invalid_format` (for example a bad date), `invalid_value` (for example an unknown allergen or
meal period), `out_of_range` and `duplicate` (a repeated date and period, or a repeated meal
name). The field paths look like `menus[1].menu_date` or `menus[0].meals[3].allergens`.

**Rate limits.** Each key has its own limit, set when the key is created (default 60 requests
per minute, at most 1000). A general limit of 60 write requests per minute per key also applies.
One import per run is plenty.

**Retries.** Because the import is idempotent, it is safe to repeat a request after a timeout
or a `5xx` response. Use exponential back-off (for example 5 s, 30 s, 2 min) and stop after a few
attempts.

## 6. Examples

### curl

```sh
curl -sS -X POST "https://menza.example.org/api/v1/dormitories/$DORMITORY_ID/menus/import" \
  -H "X-API-Key: $KOLIKAJA_API_KEY" \
  -H "Content-Type: application/json" \
  --data @week.json
```

### Python (standard library only)

```python
import json, os, time, urllib.request, urllib.error

BASE = "https://menza.example.org"
DORMITORY_ID = os.environ["KOLIKAJA_DORMITORY_ID"]
API_KEY = os.environ["KOLIKAJA_API_KEY"]          # never hard-code the key

def import_menus(menus, attempts=4):
    body = json.dumps({"menus": menus}).encode("utf-8")
    url = f"{BASE}/api/v1/dormitories/{DORMITORY_ID}/menus/import"
    for attempt in range(attempts):
        req = urllib.request.Request(url, data=body, method="POST", headers={
            "X-API-Key": API_KEY, "Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(req, timeout=30) as resp:
                return json.load(resp)["data"]
        except urllib.error.HTTPError as e:
            error = json.load(e).get("error", {})
            if e.code == 429:
                time.sleep(int(e.headers.get("Retry-After", "60")))
            elif e.code >= 500:
                time.sleep(5 * 4 ** attempt)
            else:
                raise RuntimeError(f"{e.code} {error.get('code')}: {error.get('details')} "
                                   f"(request {error.get('request_id')})") from None
        except urllib.error.URLError:
            time.sleep(5 * 4 ** attempt)
    raise RuntimeError("import failed after retries")

result = import_menus([
    {"menu_date": "2026-12-07", "meals": [
        {"name": "Gulyásleves", "category": "Leves", "allergens": ["celery"]},
        {"name": "Rántott csirkemell rizzsel", "category": "A menü",
         "allergens": ["gluten", "eggs", "milk"]},
    ]},
])
for item in result:
    print(item["menu_date"], item["outcome"], item["meals_created"], item["meals_updated"], item["meals_removed"])
```

### Reading back

A key with `menus:read` (or `menus:write`) can check what members see:

```
GET {base}/api/v1/dormitories/{dormitoryId}/menus/week?date=2026-12-07
GET {base}/api/v1/dormitories/{dormitoryId}/menus?from=2026-12-07&to=2026-12-13&include_drafts=true
```

`include_drafts=true` works for keys with `menus:write` and for moderators.

## 7. Testing an integration

- Run a local server with `docker compose up -d --build` (see the README), create an account,
  make it administrator with `docker compose exec api /app/admin promote --email you@example.org`,
  create a dormitory and an API key in the web app at `http://localhost:8080`.
- Send menus with `"status": "draft"` first. Check them in **Kezelés → Heti menü**, then send
  them again with `published`, or publish them there.
- Every response carries a `X-Request-ID` header. Quote it when you report a problem to the operator.

## 8. Versioning

The URL version is `/api/v1`. Within `v1`, fields may be added to responses, so ignore fields you
do not know. Breaking changes get a new URL version. The contract of each release is attached to
the GitHub release as `openapi-vX.Y.Z.yaml`.
