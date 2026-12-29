package conversation

import "testing"

func TestIsPastedImagePath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/tmp/print.png", true},
		{"/tmp/foto.JPG", true},
		{"/tmp/foto.jpeg", true},
		{"/tmp/anim.gif", true},
		{"/tmp/foto.webp", true},
		{"/tmp/video.mp4", false},
		{"/tmp/documento.pdf", false},
		{"/tmp/arquivo", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := isPastedImagePath(tc.path); got != tc.want {
			t.Errorf("isPastedImagePath(%q) = %v, quer %v", tc.path, got, tc.want)
		}
	}
}
