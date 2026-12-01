# Languages and themes

English and Hindi, worded by administrators without a release; and light, dark or the device's own colours.

## Languages

### What is in which language

| What | Language |
|---|---|
| Web screens | The reader's (see below) |
| The server's refusals and messages (`error.message`, `fields`) | `Accept-Language`, else English |
| Notifications, emails and text messages | The recipient's profile language; to someone without an account, that of the request that caused it |
| Activity and audit descriptions, permission and role names | The reader's |
| Invoice PDFs: their own words and dates | The language asked for (`?language=hi`, which the screens send), else the reader's |
| What an invoice holds: its lines, notes, names, tax name | As written; a line made by a subscription is written in English |
| Dates inside messages, and sign-in times (UTC) | The recipient's: English or Hindi; another language gets English months |
| The audit log's CSV column names | English |
| Terms and privacy pages | Translated placeholders; replace both |
| Names people type: teams, plans, roles they add, profile fields | As typed |

**The reader's language** is the first of these that is offered: the profile's, the one chosen in this browser, the
browser's own languages, the installation's default (Settings → Workspace). The switcher in the top bar and on the
sign-in screens changes it; signed in, it is saved to the account.

### How wording is kept

| Platform | For | Key | Shipped in |
|---|---|---|---|
| `web` | The web screens | The English text | `catalogue/web.hi.json` |
| `server` | The server's own messages | The English text; names in braces, such as `{name}`, match anything filled in | `catalogue/server.hi.json` |
| `mobile` | A mobile application | Names of your choosing, such as `checkout.pay_button` | `catalogue/mobile.en.json`, `mobile.hi.json` (empty) |

The files are in `backend-go/internal/modules/translations/catalogue` and are built into the program. The database holds
only what administrators changed or added. For each key the order is: the language's changed wording, its shipped
wording, then English.

Message wording (emails, texts, notifications) is separate: built in per language
(`notifications/catalogue_hi.go`) and edited under Administration → Templates, with a language selector. A language
without wording of its own sends the English.

### For administrators

Administration → Languages (`/admin/translations`), with `platform:translations.translation.read` and `.update`
(Super Administrator and Administrator by default).

- **Texts**: pick a program and language, search, filter by built-in, changed, added or missing; edit one, undo a
  change, or export and import a JSON file (at most 3,000 entries; one wrong entry and nothing changes).
- A translation must keep exactly the names in braces that the English has.
- **Languages**: add one (code such as `ta` or `pt-BR`), translate it, then switch it on. English cannot be switched
  off, nor can the language new accounts get.
- Changes are audited. The screen of the person editing changes at once; other open screens on reload, or when they
  ask again after five minutes. Every server instance uses them at once.

### For a mobile application

No mobile application is part of this kit. The server is ready for one:

| Address | Answer |
|---|---|
| `GET /api/v1/i18n/languages` | The offered languages and the default |
| `GET /api/v1/i18n/mobile/{language}` | `{ platform, language, messages }`: the server's wording and the mobile texts, English underneath |

Both are public. The second has an `ETag`; send `If-None-Match` and a `304` says nothing changed. Send
`Accept-Language` with every request to have refusals in the same language, and `PUT /api/v1/profile/language` to save
the choice. Add the application's texts on the Languages screen (program "Mobile app"), or ship them in
`mobile.en.json` and `mobile.hi.json`.

### Adding text, as a developer

- Screens: write English inside `tr('…')`, `trx('…', parts)` for sentences holding a link, or `msg('…')` where a text
  is declared before it is shown. Add the Hindi to `web.hi.json`.
- Server: write the English where it is said and add the Hindi to `server.hi.json`.
- A new language shipped with the program: add `<platform>.<code>.json`, a row in a migration, and message wording.

Tests fail when a screen text or server sentence has no Hindi, when Hindi is left for a text no longer shown, when
names in braces differ, when a sentence is written into a screen without `tr`, and when a screen shows an untranslated
text (`i18n.test.ts`, `translated.test.tsx`, `catalogue_test.go`, `templates_test.go`).

**The shipped Hindi was written with an AI assistant and has not been reviewed by a native speaker.** Have it reviewed.

## Themes

Light, dark, or **System** (the default), from the top bar and the sign-in screens.

- Kept in the browser, not on the account: each device has its own choice.
- `public/theme.js` applies it before the page is painted. It is a file because the Content-Security-Policy allows no
  inline scripts.
- `src/theme.css` holds every colour; `[data-theme='dark']` on `<html>` selects the dark set. Tailwind's `dark:`
  variant follows the same attribute.
- Tests: `theme.test.tsx`, `e2e/preferences.spec.ts`.
