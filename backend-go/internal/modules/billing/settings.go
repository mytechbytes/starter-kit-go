package billing

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// Names of the stored settings.
const (
	keyCurrency = "billing_currency"
	keyDueDays  = "billing_due_days"
	keyTax      = "billing_tax"
	keySeller   = "billing_seller"
	// What limits a team that is on no plan.
	keyFreeLimits = "billing_free_limits"
)

// TaxRule is the tax put on invoices unless one says otherwise.
type TaxRule struct {
	Label string `json:"label"`
	// RateBps is hundredths of a percent: 1800 is 18%.
	RateBps int `json:"rateBps"`
	// Mode is TaxSingle, or "" which means the same, or TaxGST. In GST, SAC is the code of the service sold and
	// ExportNote what is printed on a supply abroad.
	Mode       string `json:"mode"`
	SAC        string `json:"sac"`
	ExportNote string `json:"exportNote"`
}

var sac = regexp.MustCompile(`^[0-9]{4,8}$`)

// Settings are the installation's choices about billing.
type Settings struct {
	// Currency is offered first.
	Currency string `json:"currency"`
	// DueDays is how long after issue an invoice is due.
	DueDays int     `json:"dueDays"`
	Tax     TaxRule `json:"tax"`
	// Seller is who the invoices are from. Without a name, the installation's is used.
	Seller Party `json:"seller"`
	// FreeLimits limit a team that is on no plan.
	FreeLimits Limits `json:"freeLimits"`
}

// Settings reads the installation's choices.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	out := Settings{FreeLimits: Limits{}}
	for key, into := range map[string]any{
		keyCurrency: &out.Currency, keyDueDays: &out.DueDays, keyTax: &out.Tax, keySeller: &out.Seller, keyFreeLimits: &out.FreeLimits,
	} {
		if err := s.o.Repository.Setting(ctx, key, into); err != nil {
			return Settings{}, err
		}
	}
	return out, nil
}

// SaveSettings replaces the choices. Invoices already issued keep what they say.
func (s *Service) SaveSettings(ctx context.Context, in Settings) (Settings, error) {
	who, err := actor(ctx)
	if err != nil {
		return Settings{}, err
	}
	problems := map[string]string{}
	if _, ok := CurrencyOf(in.Currency); !ok {
		problems["currency"] = "Choose a currency from the list."
	}
	if in.DueDays < 0 || in.DueDays > 365 {
		problems["dueDays"] = "Choose from 0 to 365 days."
	}
	in.Tax.Label = strings.TrimSpace(in.Tax.Label)
	if len([]rune(in.Tax.Label)) > 30 {
		problems["tax.label"] = "Use at most 30 characters."
	}
	if in.Tax.RateBps < 0 || in.Tax.RateBps > 10_000 {
		problems["tax.rateBps"] = "Choose a rate from 0 to 100 percent."
	}
	var ok bool
	switch in.Tax.Mode {
	case "":
		in.Tax.Mode = TaxSingle
	case TaxSingle, TaxGST:
	default:
		problems["tax.mode"] = "Choose how tax is worked out."
	}
	in.Tax.SAC = strings.TrimSpace(in.Tax.SAC)
	if in.Tax.SAC != "" && !sac.MatchString(in.Tax.SAC) {
		problems["tax.sac"] = "Enter a code of 4 to 8 digits, or leave this empty."
	}
	if in.Tax.ExportNote, ok = trimmed(in.Tax.ExportNote, 300); !ok {
		problems["tax.exportNote"] = "Use at most 300 characters."
	}
	in.Seller.State = strings.TrimSpace(in.Seller.State)
	if in.Tax.Mode == TaxGST {
		in.Seller.Country = india
		if _, known := stateOf(in.Seller.State); !known {
			problems["seller.state"] = "Choose the state you are registered in."
		}
	} else {
		in.Seller.Country, in.Seller.State = "", ""
	}
	if in.Seller.Name, ok = trimmed(in.Seller.Name, 100); !ok {
		problems["seller.name"] = "Use at most 100 characters."
	}
	if in.Seller.Address, ok = trimmed(in.Seller.Address, 300); !ok {
		problems["seller.address"] = "Use at most 300 characters."
	}
	if in.Seller.TaxID, ok = trimmed(in.Seller.TaxID, 50); !ok {
		problems["seller.taxId"] = "Use at most 50 characters."
	}
	if in.FreeLimits == nil {
		in.FreeLimits = Limits{}
	}
	checkLimits(in.FreeLimits, "freeLimits", problems)
	if len(problems) > 0 {
		return Settings{}, httpx.Invalid(problems)
	}
	in.Seller.Contact, in.Seller.Email = "", ""
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		for key, value := range map[string]any{
			keyCurrency: in.Currency, keyDueDays: in.DueDays, keyTax: in.Tax, keySeller: in.Seller, keyFreeLimits: in.FreeLimits,
		} {
			if err := s.o.Repository.SetSetting(ctx, key, value, who); err != nil {
				return err
			}
		}
		return s.record(ctx, "billing.settings_changed", "billing_settings", who, uuid.Nil, nil)
	})
	return in, err
}
