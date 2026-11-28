package shop

import (
	"strconv"
	"strings"
)

// INR formats paise as Indian rupees with lakh grouping: 123456700 → "₹12,34,567".
// Paise are shown only when non-zero.
func INR(paise int64) string {
	neg := paise < 0
	if neg {
		paise = -paise
	}
	rupees, p := paise/100, paise%100
	s := strconv.FormatInt(rupees, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		s = strings.Join(parts, ",") + "," + tail
	}
	if p != 0 {
		s += "." + strconv.FormatInt(p/10, 10) + strconv.FormatInt(p%10, 10)
	}
	if neg {
		s = "-" + s
	}
	return "₹" + s
}

// ParseINR reads "1,250" or "1250.50" into paise. ok=false for invalid or negative input.
func ParseINR(s string) (int64, bool) {
	s = strings.TrimSpace(strings.NewReplacer(",", "", "₹", "", " ", "").Replace(s))
	if s == "" {
		return 0, false
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 || whole == "" {
		return 0, false
	}
	r, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || r < 0 || r > 1_000_000_000 {
		return 0, false
	}
	var p int64
	if frac != "" {
		if len(frac) == 1 {
			frac += "0"
		}
		v, err := strconv.ParseInt(frac, 10, 64)
		if err != nil || v < 0 {
			return 0, false
		}
		p = v
	}
	return r*100 + p, true
}

// RupeesInput renders paise for an <input> value ("1250" or "1250.50").
func RupeesInput(paise int64) string {
	if paise%100 == 0 {
		return strconv.FormatInt(paise/100, 10)
	}
	return strconv.FormatInt(paise/100, 10) + "." + strconv.FormatInt(paise%100/10, 10) + strconv.FormatInt(paise%10, 10)
}
