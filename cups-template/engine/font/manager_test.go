package font

import (
	"testing"

	"cups-template/fonts"
)

func TestPrintableAndMeasure(t *testing.T) {
	m, err := NewDefault(203)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ in, want string }{
		{"Água com gás  R$ 6,00", "Água com gás  R$ 6,00"},
		{"A🍕B", "AB"},
		{"A 🍕 B", "A B"},
		{"🍕 Pizza", "Pizza"},
		{"Pizza 🍕", "Pizza"},
		{"👨‍👩‍👧 Família 👍🏽🇧🇷 ok", "Família ok"},
		{"1️⃣ item", "1 item"},
		{"★\ufe0f novo", "★ novo"},
		{"a\u200db\u00adc", "abc"},
		{"a\tb", "a b"},
		{"🍕", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := m.Printable(fonts.Family, 400, c.in); got != c.want {
			t.Errorf("Printable(%q) = %q, want %q", c.in, got, c.want)
		}
		got, _, err := m.Measure(fonts.Family, 400, 14, c.in)
		if err != nil {
			t.Fatal(err)
		}
		if want, _, _ := m.Measure(fonts.Family, 400, 14, c.want); got != want {
			t.Errorf("Measure(%q) = %v, want %v", c.in, got, want)
		}
	}

	short, h1, _ := m.Measure(fonts.Family, 400, 14, "abcdef")
	lines, h2, _ := m.Measure(fonts.Family, 400, 14, "abc\nabcdef")
	if short != lines || h1 != h2 {
		t.Errorf("multi-line = %vx%v, want widest line %vx%v", lines, h2, short, h1)
	}
}
