package shop

import "testing"

func TestINR(t *testing.T) {
	for in, want := range map[int64]string{0: "₹0", 99900: "₹999", 125000: "₹1,250", 12345670: "₹1,23,456.70", 1234567800: "₹1,23,45,678"} {
		if got := INR(in); got != want {
			t.Errorf("INR(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestParseINR(t *testing.T) {
	ok := map[string]int64{"1250": 125000, "1,250.5": 125050, "₹ 99.99": 9999, "0": 0}
	for in, want := range ok {
		if got, good := ParseINR(in); !good || got != want {
			t.Errorf("ParseINR(%q) = %d,%v", in, got, good)
		}
	}
	for _, in := range []string{"", "-5", "abc", "1.234", ".5"} {
		if _, good := ParseINR(in); good {
			t.Errorf("ParseINR(%q) should fail", in)
		}
	}
}
