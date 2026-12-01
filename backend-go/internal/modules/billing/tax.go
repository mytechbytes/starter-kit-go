// Tax. Either one rate is put on every invoice, or India's GST is worked out from where the seller and the team are:
// central and state tax within the seller's state, integrated tax between states, and none on supplies abroad. This
// computes and prints; what an installation must charge and say is for its accountant to decide.

package billing

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// How tax is worked out.
const (
	TaxSingle = "single"
	TaxGST    = "gst"
)

const india = "IN"

// State is a state or territory as India's GST numbers it.
type State struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Union says its own half of the tax is the union territory's (UTGST), not a state's.
	Union bool `json:"-"`
}

// States are the places GST names, by their codes.
var States = []State{
	{"01", "Jammu and Kashmir", false}, {"02", "Himachal Pradesh", false}, {"03", "Punjab", false}, {"04", "Chandigarh", true},
	{"05", "Uttarakhand", false}, {"06", "Haryana", false}, {"07", "Delhi", false}, {"08", "Rajasthan", false},
	{"09", "Uttar Pradesh", false}, {"10", "Bihar", false}, {"11", "Sikkim", false}, {"12", "Arunachal Pradesh", false},
	{"13", "Nagaland", false}, {"14", "Manipur", false}, {"15", "Mizoram", false}, {"16", "Tripura", false},
	{"17", "Meghalaya", false}, {"18", "Assam", false}, {"19", "West Bengal", false}, {"20", "Jharkhand", false},
	{"21", "Odisha", false}, {"22", "Chhattisgarh", false}, {"23", "Madhya Pradesh", false}, {"24", "Gujarat", false},
	{"26", "Dadra and Nagar Haveli and Daman and Diu", true}, {"27", "Maharashtra", false}, {"29", "Karnataka", false},
	{"30", "Goa", false}, {"31", "Lakshadweep", true}, {"32", "Kerala", false}, {"33", "Tamil Nadu", false},
	{"34", "Puducherry", false}, {"35", "Andaman and Nicobar Islands", true}, {"36", "Telangana", false},
	{"37", "Andhra Pradesh", false}, {"38", "Ladakh", true}, {"97", "Other Territory", true},
}

func stateOf(code string) (State, bool) {
	i := slices.IndexFunc(States, func(s State) bool { return s.Code == code })
	if i < 0 {
		return State{}, false
	}
	return States[i], true
}

// A GSTIN: the state's code, the holder's PAN, which registration of theirs it is, "Z", and a check character.
var gstin = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)

var country = regexp.MustCompile(`^[A-Z]{2}$`)

// TaxLine is one part of a tax.
type TaxLine struct {
	Label   string `json:"label"`
	RateBps int    `json:"rateBps"`
	Minor   int64  `json:"minor"`
}

// Details is who a team is billed as.
type Details struct {
	LegalName string
	Address   string
	// Country is an ISO 3166 code, and State, in India, the GST code; both empty where not said.
	Country string
	State   string
	TaxID   string
}

// assess puts the tax on an invoice, whose subtotal, discount, rate and label are set. In GST mode the label and parts
// follow from where the two parties are, and the rate is the whole of it. A draft keeps the rate chosen for it even
// where none applies today; an invoice being issued records the rate that did.
func assess(settings Settings, team Details, invoice *Invoice, issuing bool) {
	net := invoice.SubtotalMinor - invoice.DiscountMinor
	invoice.TaxLines, invoice.PlaceOfSupply, invoice.TaxCode, invoice.TaxNote = []TaxLine{}, "", "", ""
	if settings.Tax.Mode != TaxGST {
		invoice.TaxMinor = Tax(net, invoice.TaxRateBps)
		invoice.TotalMinor = net + invoice.TaxMinor
		return
	}
	invoice.TaxLabel, invoice.TaxCode = "GST", settings.Tax.SAC
	if team.Country != "" && team.Country != india {
		// A supply abroad is zero-rated.
		if issuing {
			invoice.TaxRateBps = 0
		}
		invoice.TaxMinor, invoice.TotalMinor = 0, net
		invoice.PlaceOfSupply, invoice.TaxNote = "Outside India ("+team.Country+")", settings.Tax.ExportNote
		return
	}
	// Where the team's address is not on record, the supply is placed where the seller is.
	place := team.State
	if place == "" {
		place = settings.Seller.State
	}
	state, known := stateOf(place)
	if known {
		invoice.PlaceOfSupply = state.Code + " " + state.Name
	}
	part := func(label string, rate int) {
		if rate > 0 {
			invoice.TaxLines = append(invoice.TaxLines, TaxLine{Label: label, RateBps: rate, Minor: Tax(net, rate)})
		}
	}
	if place == settings.Seller.State {
		own := "SGST"
		if state.Union {
			own = "UTGST"
		}
		part("CGST", invoice.TaxRateBps/2)
		part(own, invoice.TaxRateBps-invoice.TaxRateBps/2)
	} else {
		part("IGST", invoice.TaxRateBps)
	}
	invoice.TaxMinor = 0
	for _, line := range invoice.TaxLines {
		invoice.TaxMinor += line.Minor
	}
	invoice.TotalMinor = net + invoice.TaxMinor
}

// shareLines divides the tax taken back among the parts of the tax charged, the last taking what rounding leaves.
func shareLines(lines []TaxLine, tax, whole int64) []TaxLine {
	out := make([]TaxLine, len(lines))
	left := tax
	for i, line := range lines {
		out[i] = line
		if i == len(lines)-1 {
			out[i].Minor = left
		} else {
			out[i].Minor = min(share(line.Minor, tax, whole), left)
		}
		left -= out[i].Minor
	}
	return out
}

// Details returns who a team is billed as: nothing where it has not said.
func (s *Service) Details(ctx context.Context, teamID uuid.UUID) (Details, error) {
	d, err := s.o.Repository.Details(ctx, teamID)
	if errors.Is(err, ErrNotFound) {
		return Details{}, nil
	}
	return d, err
}

// SaveDetails replaces who a team is billed as. Invoices already issued keep what they say.
func (s *Service) SaveDetails(ctx context.Context, teamID uuid.UUID, in Details) (Details, error) {
	who, err := actor(ctx)
	if err != nil {
		return Details{}, err
	}
	problems := map[string]string{}
	var ok bool
	if in.LegalName, ok = trimmed(in.LegalName, 100); !ok {
		problems["legalName"] = "Use at most 100 characters."
	}
	if in.Address, ok = trimmed(in.Address, 300); !ok {
		problems["address"] = "Use at most 300 characters."
	}
	in.Country, in.State = strings.ToUpper(strings.TrimSpace(in.Country)), strings.TrimSpace(in.State)
	if in.Country != "" && !country.MatchString(in.Country) {
		problems["country"] = "Choose a country."
	}
	if in.Country != india {
		in.State = ""
	} else if _, known := stateOf(in.State); in.State != "" && !known {
		problems["state"] = "Choose a state."
	}
	if in.TaxID, ok = trimmed(in.TaxID, 30); !ok {
		problems["taxId"] = "Use at most 30 characters."
	} else if in.Country == india && in.TaxID != "" {
		in.TaxID = strings.ToUpper(in.TaxID)
		switch {
		case !gstin.MatchString(in.TaxID):
			problems["taxId"] = "Enter a GSTIN of 15 characters, or leave this empty."
		case in.State == "":
			problems["state"] = "Choose the state the GSTIN is of."
		case !strings.HasPrefix(in.TaxID, in.State):
			problems["taxId"] = "This GSTIN is of another state than the one chosen."
		}
	}
	if len(problems) > 0 {
		return Details{}, httpx.Invalid(problems)
	}
	err = s.o.TX.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.o.Repository.LockTeam(ctx, teamID); err != nil {
			return missing(err)
		}
		if err := s.o.Repository.SaveDetails(ctx, teamID, in, who); err != nil {
			return err
		}
		return s.record(ctx, "billing.details_updated", "team", teamID, teamID, nil)
	})
	return in, err
}
