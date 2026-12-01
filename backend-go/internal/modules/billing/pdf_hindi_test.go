package billing

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"starterkit/internal/modules/translations/catalogue"
)

// hindi says an invoice's words as the built-in Hindi has them.
func hindi(t *testing.T) Words {
	t.Helper()
	built, err := catalogue.Load(Translations())
	if err != nil {
		t.Fatal(err)
	}
	return Words{Language: "hi", Say: func(text string) string {
		if said := built["server"]["hi"][text]; said != "" {
			return said
		}
		t.Errorf("no Hindi for %q", text)
		return text
	}}
}

func hindiInvoice() Detail {
	number := "INV-2027-000002"
	issued := on("2027-02-01")
	due := on("2027-02-15")
	detail := Detail{Invoice: Invoice{
		Number: &number, Status: PartiallyPaid, Currency: "INR", SubtotalMinor: 100000, TaxLabel: "GST", TaxRateBps: 1800,
		TaxMinor: 18000, TotalMinor: 118000, PaidMinor: 18000, RefundedMinor: 100, IssuedAt: &issued, DueOn: &due,
		BilledTo:   Party{Name: "क्षितिज प्रौद्योगिकी प्राइवेट लिमिटेड", Contact: "श्रीमती प्रिया शर्मा", Address: "१२, गाँधी मार्ग\nनई दिल्ली"},
		BilledFrom: Party{Name: "Starter Kit", TaxID: "29ABCDE1234F1Z5"},
		Notes:      "₹ 1,180 " + strings.Repeat("कृपया नियत तिथि से पहले भुगतान करें। धन्यवाद। ", 8) + strings.Repeat("अत्यावश्यक", 30),
	}}
	detail.Items = []Item{{Description: "Pro योजना — मासिक सदस्यता (हिन्दी और English)", Quantity: 1, UnitMinor: 100000, AmountMinor: 100000}}
	return detail
}

// The shaping is the shaper's; what is checked here is that Hindi is written, wrapped and kept whole. How it looks was
// looked at: set INVOICE_PDF to a file's name to keep the document.
func TestAnInvoiceIsWrittenInHindi(t *testing.T) {
	data, err := PDF(hindiInvoice(), on("2027-03-01"), hindi(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	if keep := os.Getenv("INVOICE_PDF"); keep != "" {
		if err := os.WriteFile(keep, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	english, err := PDF(hindiInvoice(), on("2027-03-01"), Words{Language: "en"})
	if err != nil || bytes.Equal(english, data) {
		t.Fatalf("the languages make the same document: %v", err)
	}
}

func TestHindiIsKeptAndBrokenBetweenSyllables(t *testing.T) {
	// Devanagari is printable, joiners among it too; a character no font here has is not.
	for given, want := range map[string]string{
		"क्षितिज ₹ 5": "क्षितिज ₹ 5", "क्‍ष": "क्‍ष", "a‍b": "a?b", "李": "?",
	} {
		if got := printable(given); got != want {
			t.Errorf("%q became %q", given, got)
		}
	}
	// A sign stays with its letter, and a joined letter with the one before.
	if got, want := clusters("क्षितिज"), []string{"क्षि", "ति", "ज"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	cut := runs("GST कर 18%")
	if len(cut) != 3 || cut[0].complex || !cut[1].complex || string(cut[1].text) != "कर" || cut[2].complex {
		t.Errorf("%+v", cut)
	}
}
