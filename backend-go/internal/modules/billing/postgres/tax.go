package postgres

import (
	"context"

	"github.com/google/uuid"

	"starterkit/internal/modules/billing"
)

// Details implements billing.Repository.
func (r *Repository) Details(ctx context.Context, teamID uuid.UUID) (billing.Details, error) {
	var d billing.Details
	err := r.db.Conn(ctx).QueryRow(ctx,
		`SELECT legal_name, address, country, state_code, tax_id FROM team_billing_details WHERE team_id = $1`, teamID).
		Scan(&d.LegalName, &d.Address, &d.Country, &d.State, &d.TaxID)
	return d, absent(err)
}

// SaveDetails implements billing.Repository.
func (r *Repository) SaveDetails(ctx context.Context, teamID uuid.UUID, d billing.Details, by uuid.UUID) error {
	_, err := r.db.Conn(ctx).Exec(ctx, `
		INSERT INTO team_billing_details (team_id, legal_name, address, country, state_code, tax_id, updated_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (team_id) DO UPDATE SET legal_name = $2, address = $3, country = $4, state_code = $5, tax_id = $6,
			updated_by = $7, updated_at = now()`,
		teamID, d.LegalName, d.Address, d.Country, d.State, d.TaxID, by)
	return err
}
