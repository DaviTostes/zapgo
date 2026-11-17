package wa

import "testing"

func TestDigitsOnly(t *testing.T) {
	cases := map[string]string{
		"+55 (11) 99999-9999": "5511999999999",
		"5511 9999 8888":      "551199998888",
		"abc":                 "",
		"":                    "",
	}
	for in, want := range cases {
		if got := digitsOnly(in); got != want {
			t.Errorf("digitsOnly(%q) = %q, quer %q", in, got, want)
		}
	}
}
