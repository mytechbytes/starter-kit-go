# Billing

Teams are put on plans and billed by invoice. They pay in cash, which administrators record, or
[online](#online-payments) through Razorpay where an account is set up, by hand or
[automatically](#automatic-payment). A plan can begin with a [free trial](#free-trials) and [limit](#plan-limits) what
a team has; [coupons](#coupons) take something off it. [Tax](#tax) is one rate, or India's GST.

## The parts

| Part | What it is | Changes after it is made |
|---|---|---|
| Plan | A name, a price, a currency and how often: every month, every year or once | Everything but its code |
| Subscription | A team on a plan, with the price agreed. A team has at most one running | It moves from period to period, or ends |
| Invoice | What a team is asked for: lines, tax, a total, a due date, both parties | A draft: anything. Issued: only what is paid against it, and its standing |
| Payment | A record of money received (`payment`) or given back (`refund`) | Only its status |
| Checkout | An attempt to take an invoice's money online, a page to pay on or a charge to a saved card, and what came of it | Its standing |
| Coupon | A discount on offer: a percentage or an amount | How often and how long it can be used |
| Credit note | What was taken back from an issued invoice | Nothing |
| Saved card | The provider's names for a card a team agreed may be charged | Its standing |

They are separate tables. A plan's price is copied into a subscription, and a subscription's into an invoice, so a
later change never rewrites what was agreed or billed.

## Money

- An amount is a whole number of the currency's smallest unit (`4900` is USD 49.00), beside an ISO 4217 code. No
  fraction is used anywhere. Yen and won have no smaller unit; Bahraini and Kuwaiti dinars have thousandths.
- Every price, line and total is at most 1,000,000,000,000 smallest units, so that a browser counts it exactly.
- Tax is a rate in hundredths of a percent on the subtotal less any discount, halves rounded up.
- Amounts of different currencies are never added together.
- Written as `USD 1,234.50`: the code, not a symbol.

## Plans and subscriptions

An administrator puts a team on a plan, from today or up to 31 days back.

- The first period is billed at once. A free plan makes no invoice.
- A team already on a plan leaves it, and what remains of a period it was billed for is
  [credited](#changing-plan-and-credit-notes).
- A plan withdrawn from offer takes nobody new; teams on it stay.
- Periods are counted from the first day: a month begun on 31 January ends on 28 February, and the next on 31 March.
- Ending a plan stops further billing. Invoices already issued stay owed.
- **Archiving or deleting a team ends its plan.** Restoring the team does not start it again.

## Free trials

A plan paid every month or year can be free for up to 365 days first.

- A team gets a trial with its **first** plan: not when it is already on one, and **once ever**. An administrator can
  bill from the start instead.
- Nothing is billed during the trial. The plan's limits apply. Periods are counted from the day it ends, which is the
  first day billed.
- Those who see invoices are told when it starts, and again up to three days before it ends.
- Changing plan during a trial ends it, with nothing to credit.

## Coupons

Administration → Billing → Coupons (`platform:billing.plan.read`, `.create`, `.update`). A coupon takes a percentage or
an amount of one currency off a subscription's invoices, for every invoice or the first 1 to 120, optionally at most so
many times and until a day.

- An administrator gives one while putting a team on a plan. Teams cannot enter codes themselves.
- What it takes off is **copied into the subscription**: changing or withdrawing the coupon takes nothing from anyone.
  Its code and discount cannot be changed.
- The invoice shows the discount on its own line, and tax is on what is left. An invoice for nothing is settled as it
  is issued.
- Invoices written by hand take no coupon.

## Changing plan and credit notes

Putting a team that is on a plan onto another **settles at once**: the new plan starts that day with a full period, and
what is left of the old period is taken back with a credit note (`CN-2026-000001`, numbered without gaps).

- The amount is the old invoice's total in proportion to the days left, rounded to the nearest smallest unit, with the
  tax taken back part by part.
- It reduces **what is still owed** on the old invoice first. What had already been **paid** becomes the team's credit.
- Credit is used by the team's next invoices of the same currency, oldest note first, as they are issued, whether a
  plan or a person made them. What is left carries on.
- Money that has become credit **cannot also be refunded**, nor its payment record cancelled. An invoice with a credit
  note against it cannot be cancelled. Cancelling an invoice that used credit gives the credit back.
- A free or cancelled invoice, or a trial, leaves nothing to credit. **Ending** a plan, or archiving a team, credits
  nothing: only changing plan does.
- Credit cannot be paid out in money, and administrators cannot write credit notes by hand.

## Tax

Administration → Billing → Billing settings → *How tax is worked out*. **This computes and prints. Have an accountant
check what your invoices must charge and say.**

| Mode | What an invoice gets |
|---|---|
| One rate | The label and rate of the settings (or of the draft) on every invoice |
| India's GST | By where the seller and the team are: see below |

| The team is | Charged |
|---|---|
| In the seller's state, or has given no address | CGST and SGST, half the rate each (UTGST in union territories without a legislature) |
| In another Indian state | IGST at the whole rate |
| Outside India | Nothing; your *note on supplies abroad* is printed |

- The seller's state is required. The SAC code, place of supply and the parts of the tax are printed.
- A team gives its name, address, country, state and GSTIN under its billing page (`team:billing.details.update`). A
  GSTIN is checked for its form and for matching the state, not looked up.
- A draft shows what it would carry now; the tax is **fixed on the day of issue**. Issued invoices keep what they say.
- Not handled: e-invoicing (IRN and QR code), reverse charge, tax collected at source, compensation cess, HSN codes by
  line, returns, and a check of the GSTIN's check character.

## Invoices

```mermaid
stateDiagram-v2
  [*] --> draft
  draft --> pending: issue
  draft --> cancelled: cancel
  pending --> partially_paid: part received
  pending --> paid: all received
  partially_paid --> paid: rest received
  paid --> refunded: all given back
  pending --> cancelled: cancel
  refunded --> cancelled: cancel
```

- A draft is the administrators' alone. A team cannot see it and nothing can be paid against it.
- Issuing numbers it (`INV-2026-000001`, restarting each year), fixes the due date and copies both parties onto it.
  Numbers have no gaps: a number is taken in the transaction that issues the invoice.
- An issued invoice cannot be edited. To correct one, cancel it and write another.
- It can be cancelled only when nothing is held or awaited against it: refund the money, or cancel the record of it.
  A cancelled invoice and its records are closed.
- **Overdue** is not a status. It is an unpaid or partly paid invoice past its due date, worked out when read.
- Plan invoices are made by the billing run. Other invoices are written by hand.

## Payments

| Status | Meaning | Counted |
|---|---|---|
| `pending` | Promised, not yet received | No, but it reduces what else can be recorded |
| `paid` | Received (for a refund: given back) | Yes |
| `failed` | Was awaited and did not come | No |
| `refunded` | A payment all of which was given back | Yes, and so are its refunds |
| `cancelled` | Recorded in error | No |

The statuses of the requirements, "Partially Paid" included, are covered: it belongs to the invoice, since a single
payment is wholly one thing.

- Never more than is left to pay, counting what is awaited.
- The currency is sent with the payment and must be the invoice's.
- The date may be at most one day ahead (it is tomorrow already somewhere) and at most five years back.
- A **reference** and **notes** may be kept. A team sees the reference; notes, reasons and who recorded it are shown to
  administrators only.

### Refunds and mistakes

Two different things:

- **Refund** — money really went back (or, [online](#refunds-online), is on its way). A new record points at the payment, up to what has not been given back. The
  invoice does **not** become owed again. An invoice paid in full and refunded in full reads `refunded`. Refunding part
  of a partly paid invoice forgives nothing: the rest stays owed.
- **Cancel record** — the record was wrong. It is kept, marked with a reason, and no longer counted, so the invoice is
  owed again. A payment with refunds is cancelled after them. A cancelled record stays cancelled.

### Recording once

Every payment and refund is sent with an `idempotencyKey`, a new UUID for each record. The same key again answers with
the record already made; the same key for anything else is refused with `409`. The invoice is locked while money is
recorded, so two people recording at once cannot take more than is owed.

## Online payments

Through Razorpay's **Payment Links**: pages Razorpay hosts. Card and bank details never reach the application, and no
script of Razorpay's runs in it.

### Setting it up

1. In the Razorpay dashboard, make API keys (**test keys** while developing). Set `RAZORPAY_KEY_ID`,
   `RAZORPAY_KEY_SECRET` and a long `RAZORPAY_WEBHOOK_SECRET` of your choosing on the server and the worker
   ([ENVIRONMENT_VARIABLES.md](ENVIRONMENT_VARIABLES.md#online-payments)). All three, or none.
2. In the dashboard add a webhook with that secret, to the address Administration → Billing → Billing settings shows:
   `APP_ORIGIN/api/v1/billing/razorpay/callback`. Choose the events `payment_link.paid`, `payment_link.expired`,
   `payment_link.cancelled`, `refund.created`, `refund.processed` and `refund.failed`. Razorpay calls only public
   addresses; on your own machine the application [asks instead](#when-news-is-lost).
3. Check that your account accepts the currencies you bill in. One it does not is refused when someone tries to pay.

### Paying

On an unpaid invoice's page, whoever holds `team:billing.payment.create` (Team Owner and Team Admin) sees **Pay
online**. The server makes a page for what is left (less anything awaited in cash), open for a day, and the browser goes
there. Pressing it again leads to the same page while it asks for the same amount. Coming back, the screen asks the
server, which asks Razorpay; nothing the browser brings back is believed.

An archived team cannot pay online. The payer's name and email address, the invoice number and the team's name are sent to Razorpay. Razorpay is asked to
send no messages of its own.

### Counting the money once

- Razorpay's callbacks are accepted only with a valid signature. They need no sign-in and are processed also while
  billing is switched off or during maintenance.
- A payment is recorded **once**, however often, in whatever order and however late the news arrives: the invoice is
  locked, and Razorpay's payment id is unique in the books.
- Online records show who paid through whom; their reference is Razorpay's payment id. They cannot be cancelled or
  settled by hand.

### When news is lost

Every minute the worker looks after open pages: it asks Razorpay about each after 10 minutes and then every 30,
withdraws a page whose invoice was paid otherwise or cancelled, and carries on with refunds not yet made.

### Money an invoice cannot take

If money arrives for an invoice that was cancelled, owes less than it, or is in another currency (or a page is paid
twice), it is **not** put on the books. It appears under Administration → Billing → *Money on no invoice* with the
reason, and whoever holds `platform:billing.payment.update` can **Give back**, which refunds it through Razorpay. Nobody
is notified: look there.

### Refunds online

*Refund online* on an online payment records the refund as awaited and asks Razorpay. It counts once Razorpay says it
is processed, at once or later; a refusal marks it failed. Money on its way back cannot be asked for twice, and a
request that was cut off is asked again without refunding twice. Where no callback arrives, a refund Razorpay does not
process at once stays awaited until the worker asks again, 30 minutes later. A refund made in Razorpay's own dashboard comes onto
the books when its callback arrives.

### Limits of what Razorpay accepts

At least INR 1.00; amounts in dinars with three decimals must end in 0; in test mode Razorpay allows a limited number
of payment links (30 when this was written). Refunds of old payments may be refused by Razorpay.

## Automatic payment

A team saves a card on Razorpay's own page, and plan invoices are charged to it. **Off unless
`RAZORPAY_RECURRING=true`**: Razorpay enables recurring payments on an account only on request, and only in rupees.

| Step | What happens |
|---|---|
| Save a card | `team:billing.details.update`. The team gives a mobile number and the most to be charged at once (up to INR 10,00,000); the server makes a Razorpay registration link, which takes INR 1.00 |
| Confirm | The server asks Razorpay about the link and the card. Once confirmed the rupee is refunded and the card is in use; a card it replaces is forgotten |
| Charge | When a **plan** invoice is issued in rupees, within the limit, the worker makes an order and asks for the money. Razorpay debits some 36 hours later, having told the card's owner |
| Count | Money is believed only from Razorpay's answer to being asked, and counted once, as for payment pages |
| Fails | The team is told; it is tried again a day later, three times in all. The invoice can be paid on a page meanwhile |
| Ends | Stopped by the team, or the team archived or deleted: Razorpay is told to forget the card. A card the bank cancels stops being used, and the team is told |

- Above the limit nothing is charged, and the team is told to pay.
- An invoice has one thing under way: a payment page cannot be opened while a charge is in progress.
- Money that arrives for an invoice no longer owing it is [set aside](#money-an-invoice-cannot-take).
- One worker at a time asks for a charge's money. A request cut off is made again only after 15 minutes, and only if
  Razorpay shows no payment on the order.
- Add the webhook events `invoice.paid`, `invoice.expired`, `token.confirmed`, `token.rejected`, `token.cancelled`,
  `token.paused`, `payment.captured`, `payment.failed` and `order.paid`. A callback only says when to ask; without any,
  the worker asks every few minutes (pages) or hourly (charges).

**Not tried against Razorpay at all.** It is written from Razorpay's documentation and tested against a stand-in. The
documentation read does not say that test mode supports recurring payments, nor that the INR 1.00 is refunded by
Razorpay, which is why the application refunds it. Charges above INR 15,000 may need the owner's approval at the bank.

## Plan limits

A plan can limit how many a team may have of:

| Limit | Counts |
|---|---|
| Members | Members, suspended ones included, and open invitations (an invitation holds a seat) |
| API keys | Keys that still work |
| Webhooks | All of them |
| Own roles | The team's own roles |
| Storage (MB) | The team's own files. Today that is its logo, so this matters once your application stores more for teams |
| API requests a month | Requests made with the team's keys in a calendar month (UTC). Refused ones are not counted; past the limit the answer is `429 plan_limit` with `Retry-After` |

- Left empty means no limit. Teams on no plan have their own limits, in the billing settings (none at first).
- The server refuses one more, wherever it is added: by the team, an administrator or an API key. An invitation can be
  accepted only if there is still room when it is.
- **A limit stops adding; it takes nothing away.** Lowering one, or moving a team to a smaller plan, removes nobody.
- A change to a plan's limits applies at once to every team on it, unlike its price.
- While billing is switched off, nothing is limited.
- The team's billing page shows what is used of what is allowed.

The built-in ceilings stay besides: 20 keys, 10 webhooks and the maximum number of own roles.

## The billing run

The worker runs it when it starts and every 15 minutes:

1. Each subscription whose period has ended moves to the next and is billed. Periods missed while the worker was
   stopped are each billed (up to 36 in one run).
2. Each free trial ending within three days is announced, once.
3. Each invoice newly overdue is announced, once.

A database rule allows one invoice per subscription period, so running twice, or on two servers, bills nothing twice.
Days are counted in UTC.

## Documents

`…/invoices/{id}/pdf` makes the PDF when asked, from what the invoice holds, so it shows the current standing (paid,
credited, refunded, balance due). `…/credit-notes/{id}/pdf` does the same for a credit note. Nothing is stored.

The document's own words and dates are in the language asked for with `?language=`, else the reader's (for an API key,
the request's `Accept-Language`). The words are part of the server's wording, so administrators can change the Hindi.
What the invoice holds is printed as it was written.

The fonts are built into the program: the Go fonts for Latin, Greek and Cyrillic, and Noto Sans for Devanagari and the
rupee sign ([fonts](../backend-go/internal/modules/billing/fonts/README.md)). A character they lack, in a name for
instance, prints as `?`.

Hindi letters join and their signs move around them. The PDF library cannot do that, so `billing/pdf_text.go` shapes
Devanagari with `go-text/typesetting` and draws it as outlines. It looks right, but **Hindi words in a PDF cannot be
searched, copied or read out**. Latin text stays ordinary text.

## Settings

Administration → Billing → Billing settings: usual currency, days to pay, how [tax](#tax) is worked out with its name
and rate, the seller's name, address, tax number and, for GST, state, and the limits of teams on no plan. Reading needs `platform:settings.settings.read`; changing needs `.update`, which the seeded
Administrator role does not have. Issued invoices keep what they say.

## Who may

| Who | Sees | Does |
|---|---|---|
| Team Owner, Team Admin | The team's plan, balance, credit, limits, issued invoices, credit notes, payments; downloads | Pay online (`team:billing.payment.create`); billing details and automatic payment (`team:billing.details.update`) |
| Member | Nothing of billing | |
| A team's own role | What it holds of `team:billing.subscription.read`, `.invoice.read`, `.payment.read` | Pay online, with `.payment.create`; details and automatic payment, with `.details.update` |
| Platform administrator | Everything | Plans, coupons, subscriptions, invoices, payments, by permission |

Another team's invoice is `404`, whatever is tried. Messages about billing go to those who may see the team's
invoices.

## Kept by the database

Whatever the program does, the database refuses:

- deleting or truncating invoices, payments, credit notes and uses of credit; changing a credit note;
- changing an issued invoice's number, amounts, parties, dates or lines;
- changing what a payment records, or reviving a failed or cancelled one;
- reopening a cancelled invoice, or an issued one going back to draft;
- more paid and credited than the total, or more refunded and turned into credit than paid;
- a payment or subscription invoice of another team than its own;
- two running subscriptions for a team, two trials, or two invoices for one period;
- deleting a checkout, two open ones for an invoice, or the provider's payment counted on two.

Every change is written to the audit log (`billing.…`).

## Where it is

Billing is a [module](MODULES.md): everything of its own is in folders of its name, in each program.

| What | Where (Go server) |
|---|---|
| Rules | `backend-go/internal/modules/billing`; what it adds to the application is in `wiring/` |
| Online payments, limits | `online.go`, `limits.go`; `gateway/` and `gateway/razorpay/` |
| Trials and coupons, credit, tax, automatic payment | `coupons.go`, `credit.go`, `tax.go`, `autopay.go`; `gateway/razorpay/recurring.go` |
| Tables | its `migrations/`; [DATABASE_DESIGN.md](DATABASE_DESIGN.md#billing) |
| Screens | `frontend/src/modules/billing`; money is read and written in `frontend/src/lib/money.ts` |
| Tests | `backend-go/internal/app/module_billing*_test.go`, the module's own `*_test.go`, and `test/` and `e2e/` in the screens' folder |

## Extending

**A currency.** Add it to `Currencies` in `billing/money.go`. If it does not have two decimal places, add it to
`lib/money.ts` too.

**Another payment provider** (Stripe, PayPal). Implement `gateway.Gateway` in the module's `gateway/`: make a page to pay
on, say what became of it, list and make refunds (once per reference), and verify and read its callbacks. Wire it in
the module's `wiring/` and `platform/config`, add its name to the callback's description and the screens' `providerName`.
The rules in `online.go` do not change. One provider can be set up at a time, and records of an earlier one can no
longer be refunded through the application.

**A new billing event.** See [NOTIFICATIONS.md](NOTIFICATIONS.md#adding-an-event).

**Another limit.** Add it to `Limited` in `billing/limits.go` with its refusal, call `Room` in the transaction that
adds one, count it where the thing is kept (a module gives `Counts` in what it adds), and name it in the screens' `limitNames`. To give some plans a
feature, aim a [feature flag](FEATURE_FLAGS.md#flags-for-some-teams) at them.

**Switching billing off.** The `billing` [feature flag](FEATURE_FLAGS.md) hides and refuses all of it, and pauses the
worker's billing.

## Not here

- **No callback from Razorpay itself has been received, and no live payment made.** On 29 November 2026 a payment of
  INR 100.00 and a refund of INR 25.00 were made with test keys on a local installation, which learned of both by asking:
  each was counted once. Callbacks, repeated and late ones included, are tested only against a stand-in written from
  Razorpay's documentation. Give the installation a public address and watch them arrive before relying on it.
- **Automatic payment has never reached Razorpay** ([above](#automatic-payment)). Cards only: no UPI or bank mandates.
- No per-seat prices, no credit notes written by hand, no paying credit out, and no coupons entered by a team.
- Tax rules for India only, and not all of them ([above](#tax)). Check what your invoices must legally say.
- No export for accounting.
- A plan is changed by an administrator; a team cannot choose one itself.
- Request limits count API keys only, not people using the screens.
