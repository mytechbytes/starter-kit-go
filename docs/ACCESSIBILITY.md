# Accessibility

The target is **WCAG 2.1, level AA**. This records what a program checks, what was changed, what was looked at by hand,
and what is still open. **It is not a claim of conformance**: nobody has used the application with a screen reader, and
no one who relies on assistive technology has tried it.

## Checked by a program

`frontend/e2e/accessibility.spec.ts`, part of `make e2e`, runs [axe-core](https://github.com/dequelabs/axe-core) with
its WCAG 2.0 and 2.1, A and AA rules over:

- the pages anyone may open;
- every page of an administrator and of their account, and every page of a team as its owner sees it;
- the search, a dialog, the account menu and the notifications menu, open;

each in light, in dark, and on a screen 320 pixels wide. It also checks that no page is wider than that screen
(1.4.10), that each page names itself in the browser's tab (2.4.2), that the keyboard can skip to the content (2.4.1)
and is taken there on a new page, and that a field's error is read with the field (3.3.1).

A new page belongs in the lists in that file. A program finds only some kinds of failure.

## Changed after the audit of November 2026

| Failing | Criterion | Now |
|---|---|---|
| Quiet text on light tints; red text on its own tint; a menu heading | 1.4.3 contrast | Darker `--muted-foreground` and `--destructive` in light; less transparency |
| Edges of inputs, boxes and drop-downs barely visible | 1.4.11 non-text contrast | `--input` at 3:1 or more against pages and cards, light and dark |
| Every tab was called "Starter Kit" | 2.4.2 page titled | Named after the page's heading |
| The keyboard went through the whole menu on every page | 2.4.1, 2.4.3 | "Skip to content", and the content takes the focus on arrival |
| Descriptions and errors not tied to their inputs | 1.3.1, 3.3.1 | `aria-describedby` |
| Buttons named otherwise than what they show (search, team, account) | 2.5.3 label in name | Their names hold their words; avatar initials are drawn by style |
| A wide table could not be scrolled by keyboard | 2.1.1 | It takes the focus when it scrolls |
| The profile page had no heading | 1.3.1 | It has one, for screen readers |

The design in `web-design-only` is unchanged: the colour changes above are the application's own
([DESIGN_MAPPING.md](DESIGN_MAPPING.md#colours-changed-for-contrast)).

## Looked at by hand

| Criterion | Finding |
|---|---|
| 1.1.1 text alternatives | Pictures beside names are decoration; small charts have a spoken summary; each large chart can be shown as a table |
| 1.3.5 purpose of inputs | Sign-in, profile and contact fields say what they are (`autocomplete`) |
| 3.1.1, 3.1.2 language | The page says its language, and the language menu says each name's |
| 4.1.3 status messages | Messages, errors and the search's progress are announced |

## Open

- **Chart colours.** The green, amber and grey series are below 3:1 against a white card (1.4.11). The legend and the
  table view carry the same facts; changing the colours means checking again that they stay apart for colour-blind
  readers.
- **Not tested:** any screen reader; zoom to 200% and wider text spacing (1.4.4, 1.4.12); a full keyboard walk through
  every control; focus visibility on every control (2.4.7); how long messages stay on screen (2.2.1); content shown on
  hover (1.4.13).
- **Documents and messages.** Invoice PDFs are not tagged for screen readers, and their Hindi is drawn as shapes, which
  cannot be read out, searched or copied. The same facts are on the invoice's page. Emails are plain text.
