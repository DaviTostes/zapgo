package callui

import (
	"math"
	"testing"
)

func TestEncodePlayoutPCMStereoDuplicatesMono(t *testing.T) {
	in := []float32{0.25, -0.5, 0.75}
	raw := encodePlayoutPCM(nil, in, 2)
	if len(raw) != len(in)*2*4 {
		t.Fatalf("len(raw) = %d, quer %d", len(raw), len(in)*2*4)
	}
	// Verifica que cada amostra mono foi duplicada identicamente nos canais L e R.
	for i, want := range in {
		off := i * 8
		left := math.Float32frombits(uint32(raw[off]) | uint32(raw[off+1])<<8 | uint32(raw[off+2])<<16 | uint32(raw[off+3])<<24)
		right := math.Float32frombits(uint32(raw[off+4]) | uint32(raw[off+5])<<8 | uint32(raw[off+6])<<16 | uint32(raw[off+7])<<24)
		if left != want || right != want {
			t.Fatalf("frame %d: L=%v R=%v, quer ambos %v", i, left, right, want)
		}
	}
}

func TestDecodeCapturePCMStereoDownmixesToMono(t *testing.T) {
	// Frame 0: L=0.2, R=0.6 -> média 0.4; Frame 1: L=-0.5, R=0.5 -> média 0.0.
	vals := []float32{0.2, 0.6, -0.5, 0.5}
	raw := encodePlayoutPCM(nil, vals, 1)
	out := decodeCapturePCM(nil, raw, 2)
	if len(out) != 2 {
		t.Fatalf("len(out) = %d, quer 2", len(out))
	}
	if math.Abs(float64(out[0]-0.4)) > 1e-6 {
		t.Fatalf("out[0] = %v, quer 0.4", out[0])
	}
	if math.Abs(float64(out[1])) > 1e-6 {
		t.Fatalf("out[1] = %v, quer 0.0", out[1])
	}
}
