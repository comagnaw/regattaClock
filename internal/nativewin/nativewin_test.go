package nativewin

import "testing"

func TestNativeScale(t *testing.T) {
	if got := nativeScale(600, 400); got != 1.5 {
		t.Errorf("nativeScale(600, 400) = %v, want 1.5", got)
	}
	if got := nativeScale(600, 0); got != 1 {
		t.Errorf("nativeScale with no Fyne height = %v, want 1", got)
	}
}

func TestFitArea(t *testing.T) {
	cases := []struct {
		name                           string
		workW, workH, chromeW, chromeH float64
		scale                          float64
		wantW, wantH                   float32
	}{
		{"100 %: the work area less the frame", 1920, 1040, 2, 32, 1, 1918, 1008},
		{"150 %: native pixels to Fyne units", 2880, 1680, 0, 60, 1.5, 1920, 1080},
		{"an unknown scale counts as 1", 1000, 800, 0, 0, 0, 1000, 800},
		{"never negative", 10, 10, 20, 20, 1, 0, 0},
	}
	for _, c := range cases {
		w, h := fitArea(c.workW, c.workH, c.chromeW, c.chromeH, c.scale)
		if w != c.wantW || h != c.wantH {
			t.Errorf("%s: fitArea = %v x %v, want %v x %v", c.name, w, h, c.wantW, c.wantH)
		}
	}
}

func TestZeroHandleIsANoOp(t *testing.T) {
	Place(0, 0) // must not panic or reach the OS
	Raise(0)
	if _, _, ok := WorkArea(0, 400); ok {
		t.Error("WorkArea with no window reported a work area")
	}
}
