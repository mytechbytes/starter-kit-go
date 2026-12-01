package billing

import (
	"slices"
	"strconv"
	"strings"
)

// Money is a whole number of a currency's smallest unit, such as cents, beside the currency's ISO 4217 code. Nothing
// here uses a fraction that could lose one.

// Currency is a currency that can be billed in.
type Currency struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Digits is how many decimal places its amounts are written with: the smallest unit is 10 to the minus Digits.
	Digits int `json:"digits"`
}

// Currencies are those the installation offers. Add one here, and to the screens' table if it does not have two digits.
var Currencies = []Currency{
	{"AED", "UAE dirham", 2}, {"AUD", "Australian dollar", 2}, {"BHD", "Bahraini dinar", 3}, {"BRL", "Brazilian real", 2},
	{"CAD", "Canadian dollar", 2}, {"CHF", "Swiss franc", 2}, {"CNY", "Chinese yuan", 2}, {"EUR", "Euro", 2},
	{"GBP", "Pound sterling", 2}, {"HKD", "Hong Kong dollar", 2}, {"INR", "Indian rupee", 2}, {"JPY", "Japanese yen", 0},
	{"KRW", "South Korean won", 0}, {"KWD", "Kuwaiti dinar", 3}, {"NZD", "New Zealand dollar", 2}, {"SAR", "Saudi riyal", 2},
	{"SEK", "Swedish krona", 2}, {"SGD", "Singapore dollar", 2}, {"USD", "US dollar", 2}, {"ZAR", "South African rand", 2},
}

// MaxAmount bounds every price, line and total, in smallest units. It is far below what a browser can count exactly.
const MaxAmount int64 = 1_000_000_000_000

// CurrencyOf returns a currency by its code.
func CurrencyOf(code string) (Currency, bool) {
	i := slices.IndexFunc(Currencies, func(c Currency) bool { return c.Code == code })
	if i < 0 {
		return Currency{}, false
	}
	return Currencies[i], true
}

// Format writes an amount as people read it on an invoice: "USD 1,234.50". The code, not a symbol, so that nobody has
// to guess whose dollar is meant.
func Format(minor int64, code string) string {
	currency, ok := CurrencyOf(code)
	if !ok {
		currency.Digits = 2
	}
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	digits := strconv.FormatInt(minor, 10)
	if pad := currency.Digits + 1 - len(digits); pad > 0 {
		digits = strings.Repeat("0", pad) + digits
	}
	whole, part := digits[:len(digits)-currency.Digits], digits[len(digits)-currency.Digits:]
	var grouped strings.Builder
	for i, d := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(d)
	}
	if part != "" {
		part = "." + part
	}
	return code + " " + sign + grouped.String() + part
}

// Tax is the tax on an amount at a rate in hundredths of a percent, halves rounded up.
func Tax(subtotal int64, rateBps int) int64 {
	// At most MaxAmount times 10,000, well within what int64 holds.
	return (subtotal*int64(rateBps) + 5_000) / 10_000
}
