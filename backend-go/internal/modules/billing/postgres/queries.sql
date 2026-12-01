-- name: GetSetting :one
SELECT value FROM system_settings WHERE key = $1;

-- name: SetSetting :exec
UPDATE system_settings SET value = $2, updated_by = $3, updated_at = now() WHERE key = $1;

-- name: InsertPlan :exec
INSERT INTO plans (id, code, name, description, price_minor, currency, interval, features, is_active, limits, trial_days)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11);

-- name: UpdatePlan :exec
UPDATE plans SET name = $2, description = $3, price_minor = $4, currency = $5, interval = $6, features = $7, is_active = $8,
    limits = $9, trial_days = $10
WHERE id = $1;

-- name: GetPlan :one
SELECT id, code, name, description, price_minor, currency, interval, features, is_active, limits, trial_days FROM plans WHERE id = $1;

-- name: ListPlans :many
SELECT p.id, p.code, p.name, p.description, p.price_minor, p.currency, p.interval, p.features, p.is_active, p.limits,
       p.trial_days,
       (SELECT count(*) FROM subscriptions s WHERE s.plan_id = p.id AND s.status = 'active') AS subscribers
FROM plans p
ORDER BY p.is_active DESC, p.price_minor, lower(p.name), p.id;

-- name: LockTeam :one
-- Held until the transaction ends, so that a team's billing changes one at a time. Deleted teams are found too: what
-- was billed to them can still be settled.
SELECT t.id, t.name, (t.deleted_at IS NOT NULL)::boolean AS deleted, (t.archived_at IS NOT NULL)::boolean AS archived,
       COALESCE(p.display_name, '') AS owner_name, COALESCE(u.email, '') AS owner_email
FROM teams t
JOIN users u ON u.id = t.owner_user_id
LEFT JOIN user_profiles p ON p.user_id = u.id
WHERE t.id = $1
FOR UPDATE OF t;

-- name: InsertSubscription :exec
INSERT INTO subscriptions (id, team_id, plan_id, status, price_minor, currency, interval, started_on, period_start, period_end,
    created_by, trial_ends_on, coupon_id, coupon_code, discount_bps, discount_minor, discount_left)
VALUES ($1, $2, $3, 'active', $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16);

-- name: GetSubscription :one
SELECT s.id, s.team_id, s.plan_id, p.name AS plan_name, s.status, s.price_minor, s.currency, s.interval, s.started_on,
       s.period_start, s.period_end, s.cancelled_at, s.trial_ends_on, s.coupon_code, s.discount_bps, s.discount_minor,
       s.discount_left
FROM subscriptions s
JOIN plans p ON p.id = s.plan_id
WHERE s.id = $1;

-- name: RunningSubscription :one
SELECT s.id, s.team_id, s.plan_id, p.name AS plan_name, s.status, s.price_minor, s.currency, s.interval, s.started_on,
       s.period_start, s.period_end, s.cancelled_at, s.trial_ends_on, s.coupon_code, s.discount_bps, s.discount_minor,
       s.discount_left
FROM subscriptions s
JOIN plans p ON p.id = s.plan_id
WHERE s.team_id = $1 AND s.status = 'active';

-- name: CancelSubscription :execrows
UPDATE subscriptions SET status = 'cancelled', cancelled_at = now() WHERE id = $1 AND status = 'active';

-- name: SetPeriod :exec
UPDATE subscriptions SET period_start = $2, period_end = $3 WHERE id = $1;

-- name: HadTrial :one
SELECT EXISTS (SELECT 1 FROM subscriptions WHERE team_id = $1 AND trial_ends_on IS NOT NULL);

-- name: SetDiscountLeft :exec
UPDATE subscriptions SET discount_left = $2 WHERE id = $1;

-- name: TrialsEnding :many
-- Trials that end within the days given and have not been spoken of, in teams in use.
SELECT s.id, s.team_id
FROM subscriptions s
JOIN teams t ON t.id = s.team_id AND t.deleted_at IS NULL AND t.archived_at IS NULL
WHERE s.status = 'active' AND s.trial_told_at IS NULL
  AND s.trial_ends_on > sqlc.arg(today)::date AND s.trial_ends_on <= sqlc.arg(until)::date
ORDER BY s.trial_ends_on, s.id
LIMIT sqlc.arg(max_rows)::int;

-- name: MarkTrialTold :execrows
UPDATE subscriptions SET trial_told_at = now() WHERE id = $1 AND trial_told_at IS NULL AND status = 'active';

-- name: DueSubscriptions :many
-- Those whose period has ended, in teams in use.
SELECT s.id, s.team_id
FROM subscriptions s
JOIN teams t ON t.id = s.team_id AND t.deleted_at IS NULL AND t.archived_at IS NULL
WHERE s.status = 'active' AND s.period_end <= sqlc.arg(today)::date
ORDER BY s.period_end, s.id
LIMIT sqlc.arg(max_rows)::int;

-- name: NextInvoiceNumber :one
INSERT INTO invoice_sequences (year, last_number) VALUES ($1, 1)
ON CONFLICT (year) DO UPDATE SET last_number = invoice_sequences.last_number + 1
RETURNING last_number;

-- name: InsertInvoice :execrows
-- Always as a draft: issuing is the step that fixes it. A period that has an invoice gets no second one: an error here
-- would spoil the transaction around it, so nothing is inserted instead.
INSERT INTO invoices (id, team_id, subscription_id, period_start, period_end, status, currency, subtotal_minor, tax_label,
    tax_rate_bps, tax_minor, total_minor, due_on, notes, created_by, discount_minor, discount_label, tax_lines,
    place_of_supply, tax_code, tax_note)
VALUES ($1, $2, $3, $4, $5, 'draft', $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)
ON CONFLICT (subscription_id, period_start) WHERE subscription_id IS NOT NULL DO NOTHING;

-- name: UpdateDraft :execrows
UPDATE invoices SET currency = $2, subtotal_minor = $3, tax_label = $4, tax_rate_bps = $5, tax_minor = $6,
    total_minor = $7, due_on = $8, notes = $9, tax_lines = $10, place_of_supply = $11, tax_code = $12, tax_note = $13
WHERE id = $1 AND status = 'draft';

-- name: DeleteItems :exec
DELETE FROM invoice_items WHERE invoice_id = $1;

-- name: InsertItem :exec
INSERT INTO invoice_items (id, invoice_id, position, description, quantity, unit_amount_minor, amount_minor)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: ListItems :many
SELECT description, quantity, unit_amount_minor, amount_minor FROM invoice_items WHERE invoice_id = $1 ORDER BY position;

-- name: IssueInvoice :execrows
UPDATE invoices SET status = $2, number = $3, issued_at = $4, due_on = $5, billed_to = $6, billed_from = $7,
    tax_label = $8, tax_rate_bps = $9, tax_minor = $10, total_minor = $11, tax_lines = $12, place_of_supply = $13,
    tax_code = $14, tax_note = $15
WHERE id = $1 AND status = 'draft';

-- name: CancelInvoice :exec
UPDATE invoices SET status = 'cancelled', cancelled_at = now() WHERE id = $1;

-- name: LockInvoice :one
-- Held until the transaction ends, so that two payments cannot both fill what is outstanding.
SELECT id, team_id, number, status, currency, total_minor, paid_minor, refunded_minor, credited_minor, converted_minor,
       due_on
FROM invoices WHERE id = $1 FOR UPDATE;

-- name: SetInvoiceMoney :exec
UPDATE invoices SET paid_minor = $2, refunded_minor = $3, status = $4, credited_minor = $5, converted_minor = $6
WHERE id = $1;

-- name: PendingAmount :one
SELECT COALESCE(sum(amount_minor), 0)::bigint FROM payments WHERE invoice_id = $1 AND kind = 'payment' AND status = 'pending';

-- name: RefundedOfPayment :one
SELECT COALESCE(sum(amount_minor), 0)::bigint FROM payments WHERE refunds_payment_id = sqlc.arg(payment_id)::uuid AND status = 'paid';

-- name: ReservedRefundsOfPayment :one
-- Given back, or on its way back.
SELECT COALESCE(sum(amount_minor), 0)::bigint FROM payments
WHERE refunds_payment_id = sqlc.arg(payment_id)::uuid AND status IN ('paid', 'pending');

-- name: SetPaymentCheck :exec
-- When a refund is to be asked about again, and the provider's name for it once it has one.
UPDATE payments SET check_at = sqlc.narg(check_at),
    reference = CASE WHEN sqlc.arg(reference)::text = '' THEN reference ELSE sqlc.arg(reference)::text END
WHERE id = sqlc.arg(id);

-- name: DueRefunds :many
SELECT id FROM payments WHERE status = 'pending' AND check_at <= sqlc.arg(now)::timestamptz
ORDER BY check_at, id LIMIT sqlc.arg(max_rows)::int;

-- name: FindProviderRecord :one
SELECT id, invoice_id, team_id, kind, refunds_payment_id, provider, status, amount_minor, currency, reference, paid_on,
       notes, idempotency_key
FROM payments WHERE provider = sqlc.arg(provider) AND reference = sqlc.arg(reference) AND kind = sqlc.arg(kind)
ORDER BY created_at LIMIT 1;

-- name: InsertCheckout :exec
INSERT INTO checkouts (id, invoice_id, team_id, provider, status, amount_minor, currency, link_id, url, expires_at,
    provider_payment_id, received_minor, received_currency, received_at, note, payment_id, started_by, check_at, created_at,
    kind, method_id, attempt, asked_payment_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23);

-- name: GetCheckout :one
SELECT * FROM checkouts WHERE id = $1;

-- name: LockCheckout :one
SELECT * FROM checkouts WHERE id = $1 FOR UPDATE;

-- name: OpenCheckout :one
SELECT * FROM checkouts WHERE invoice_id = $1 AND status IN ('creating', 'open');

-- name: CheckoutByLink :one
SELECT * FROM checkouts WHERE provider = sqlc.arg(provider) AND link_id = sqlc.arg(link_id)::text;

-- name: CheckoutByMoney :one
SELECT * FROM checkouts WHERE provider = sqlc.arg(provider) AND provider_payment_id = sqlc.arg(provider_payment_id)::text;

-- name: SaveCheckout :exec
UPDATE checkouts SET status = $2, link_id = $3, url = $4, provider_payment_id = $5, received_minor = $6,
    received_currency = $7, received_at = $8, note = $9, payment_id = $10, cancel_wanted = $11, checked_at = $12,
    check_at = $13, asked_payment_id = $14
WHERE id = $1;

-- name: DueCheckouts :many
SELECT id FROM checkouts
WHERE (status IN ('creating', 'open', 'returning') OR cancel_wanted) AND check_at <= sqlc.arg(now)::timestamptz
ORDER BY check_at, id LIMIT sqlc.arg(max_rows)::int;

-- name: UnpayableCheckouts :many
-- Open pages whose invoice can no longer take what they ask for: paid otherwise, cancelled, or partly paid.
SELECT c.id
FROM checkouts c
JOIN invoices i ON i.id = c.invoice_id
WHERE c.status = 'open' AND c.kind = 'link' AND (i.status NOT IN ('pending', 'partially_paid') OR i.total_minor - i.paid_minor - i.credited_minor - (
    SELECT COALESCE(sum(p.amount_minor), 0) FROM payments p
    WHERE p.invoice_id = i.id AND p.kind = 'payment' AND p.status = 'pending') < c.amount_minor)
ORDER BY c.id LIMIT sqlc.arg(max_rows)::int;

-- name: UnappliedMoney :many
SELECT c.*, i.number AS invoice_number, t.name AS team_name
FROM checkouts c
JOIN invoices i ON i.id = c.invoice_id
JOIN teams t ON t.id = c.team_id
WHERE c.status IN ('unapplied', 'returning')
ORDER BY c.received_at, c.id LIMIT 200;

-- name: InsertPayment :exec
INSERT INTO payments (id, invoice_id, team_id, kind, refunds_payment_id, provider, status, amount_minor, currency,
    reference, paid_on, notes, recorded_by, idempotency_key, provider_data)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15);

-- name: GetPayment :one
SELECT id, invoice_id, team_id, kind, refunds_payment_id, provider, status, amount_minor, currency, reference, paid_on,
       notes, idempotency_key
FROM payments WHERE id = $1;

-- name: FindPaymentByKey :one
SELECT id, invoice_id, team_id, kind, refunds_payment_id, provider, status, amount_minor, currency, reference, paid_on,
       notes, idempotency_key
FROM payments WHERE idempotency_key = $1;

-- name: SetPaymentStatus :exec
UPDATE payments SET status = $2, cancel_reason = $3 WHERE id = $1;

-- name: CountRefunds :one
SELECT count(*) FROM payments WHERE refunds_payment_id = sqlc.arg(payment_id)::uuid AND status <> 'cancelled';

-- name: OverdueUntold :many
SELECT i.id, i.team_id
FROM invoices i
JOIN teams t ON t.id = i.team_id AND t.deleted_at IS NULL
WHERE i.status IN ('pending', 'partially_paid') AND i.due_on < sqlc.arg(today)::date AND i.overdue_told_at IS NULL
ORDER BY i.due_on, i.id
LIMIT sqlc.arg(max_rows)::int;

-- name: MarkOverdueTold :execrows
UPDATE invoices SET overdue_told_at = now()
WHERE id = $1 AND overdue_told_at IS NULL AND status IN ('pending', 'partially_paid');
