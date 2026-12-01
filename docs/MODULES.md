# Modules

An optional part of the kit is a **module**: everything of its own is in folders of its name, in the React application
and the Go server. The core never names one. This page is how to take one out, and how to add one.

A module is not a [feature flag](FEATURE_FLAGS.md): a flag switches something off while the application runs, a module
decides whether it is there at all.

## The modules

| Module | What it is |
|---|---|
| `announcements` | Notices to everyone |
| `billing` | Plans, invoices, payments, tax, credit, online payments |
| `integrations` | API keys and webhooks |
| `maintenance` | Maintenance mode |
| `onboarding` | The getting-started checklist |
| `search` | Finding pages and records |

None needs another.

## Taking one out

First see that the kit works without it, in a copy:

```bash
scripts/without-module.py billing /tmp/kit-without-billing
```

Then list what it is, and remove it:

```bash
scripts/remove-module.py billing
```

```bash
scripts/remove-module.py billing --yes
```

`--yes` removes only files that are committed and unchanged, so `git restore` brings them back. Run the tests, and
commit.

A database already in use keeps the module's tables and rows: nothing is dropped for you. The program no longer reads
them.

What stays in the core after a module has gone is harmless, and listed here so that it surprises nobody:

- `billing`: the server still reads the `RAZORPAY_…` settings, and ignores them.

## Adding one

```bash
scripts/new-module.py reports
```

This copies `templates/module/` into the screens and the server. What comes out builds and passes its tests: a screen in
the menu, an address that answers someone signed in, their words and a test on each side.

Then:

1. **Words.** Give each text its Hindi in the module's `words/web.hi.json`. What the server says to a person goes in
   `words/server.hi.json`.
2. **Permissions and tables.** Add `migrations/` to the module, seeding its own permissions, put them in what `Module()`
   returns, and a `sqlc.yaml` beside the queries. A table the application may not delete from says so in a comment
   beginning `kept:`. Never let a core table refer to a module's.
3. **Description.** Say what each address does in the module's `openapi.yaml`: a test compares it with what is served.
4. **Browser tests** go in the screens' module, in `e2e/`.

### What a module can add

| In | Add by |
|---|---|
| Screens | A field of `defineModule` in `module.tsx`: addresses, menu pages and headings, settings sections, team tabs, notices, parts of pages, search choices, the top bar. `core/module.ts` describes each |
| Go server | A field of `module.Module` (what it is) or `module.Parts` (what it runs): addresses, jobs, pruning, plan limits, dashboard figures, search, export of a person's data, what programs may reach, audit wording, flags, sample data. `internal/module/module.go` describes each |

Messages people are sent are the module's too: it registers them from an `init` function with `notifications.Add`.

Where the core has no place for what you need, give it one: an interface with a harmless answer when nothing implements
it. Do not import a module from the core. Tests fail if you do.

### Names

A module's name is one word in small letters. It is the name of its folders, of its migrations' history, and of its
permissions' middle part (`platform:reports.report.read`). Its tests of the whole application are
`internal/app/module_<name>_test.go` (or `module_<name>_*_test.go`): that is how the scripts know them.

## Proof

`.github/workflows/modules.yml` builds and tests the kit without each module in turn and without all of them, and a kit
with a new module made from the template. The list of modules is read from the folders, so a new one joins without an
edit there.
