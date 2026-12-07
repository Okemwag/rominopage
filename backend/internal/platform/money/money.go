// Package money represents amounts in integer minor units (SPEC §4). JSON
// carries them as strings so JavaScript clients never lose precision
// (B§14.1); input accepts strings or integers.
package money

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Minor is an amount in the currency's minor unit (KSh 2,499.00 = 249900).
type Minor int64

func (m Minor) MarshalJSON() ([]byte, error) {
	return json.Marshal(strconv.FormatInt(int64(m), 10))
}

var ErrInvalid = errors.New("amount must be a whole number of minor units, like \"249900\" for KSh 2,499.00")

func (m *Minor) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		return nil
	}
	s = strings.Trim(s, `"`)
	if !regexp.MustCompile(`^-?[0-9]{1,18}$`).MatchString(s) {
		return ErrInvalid
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return ErrInvalid
	}
	*m = Minor(n)
	return nil
}

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// ValidCurrency reports whether c looks like an ISO 4217 code.
func ValidCurrency(c string) bool { return currencyPattern.MatchString(c) }

// zeroDecimal lists ISO 4217 currencies without a minor unit that we may see;
// every other currency is treated as having two decimals.
var zeroDecimal = map[string]bool{"UGX": true, "RWF": true, "BIF": true, "DJF": true, "GNF": true, "KMF": true, "XAF": true, "XOF": true, "JPY": true, "KRW": true}

// threeDecimal lists ISO 4217 currencies with three decimals.
var threeDecimal = map[string]bool{"BHD": true, "IQD": true, "JOD": true, "KWD": true, "LYD": true, "OMR": true, "TND": true}

// Exponent is the number of decimals in the currency's minor unit (ISO 4217).
func Exponent(currency string) int {
	switch {
	case zeroDecimal[currency]:
		return 0
	case threeDecimal[currency]:
		return 3
	}
	return 2
}

var majorPattern = regexp.MustCompile(`^([0-9]{1,15})(?:\.([0-9]+))?$`)

// ParseMajor converts a typed amount such as "25,000.50" into minor units
// without floating point. Thousands separators and spaces are ignored;
// exponents, signs and more decimals than the currency allows are rejected.
func ParseMajor(s, currency string) (Minor, error) {
	clean := strings.NewReplacer(",", "", " ", "", " ", "").Replace(strings.TrimSpace(s))
	m := majorPattern.FindStringSubmatch(clean)
	exp := Exponent(currency)
	if m == nil || len(m[2]) > exp {
		return 0, ErrInvalid
	}
	whole, err := strconv.ParseInt(m[1], 10, 64)
	if err != nil {
		return 0, ErrInvalid
	}
	frac := m[2] + strings.Repeat("0", exp-len(m[2]))
	scale := int64(1)
	for range exp {
		scale *= 10
	}
	var f int64
	if frac != "" {
		f, _ = strconv.ParseInt(frac, 10, 64)
	}
	return Minor(whole*scale + f), nil
}
