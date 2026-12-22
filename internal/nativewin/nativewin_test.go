package nativewin

import "testing"

func TestStackOffset(t *testing.T) {
	cases := []struct {
		name                    string
		above, scale, chrome    float64
		slot                    int
		frameHeight, workHeight float64
		want                    float64
	}{
		{"first slot sits at the top", 0, 1, 28, 0, 300, 1000, 0},
		{"second slot under the first's frame", 250, 1, 28, 1, 400, 1000, 278},
		{"third slot under both frames", 650, 1, 28, 2, 290, 1000, 706},
		{"native units scale the content", 250, 1.5, 40, 1, 400, 2000, 415},
		{"clamped onto the bottom of the work area", 900, 1, 28, 2, 300, 1000, 700},
		{"never above the work area", 0, 1, 28, 0, 1200, 1000, 0},
	}
	for _, c := range cases {
		if got := stackOffset(c.above, c.scale, c.chrome, c.slot, c.frameHeight, c.workHeight); got != c.want {
			t.Errorf("%s: stackOffset = %v, want %v", c.name, got, c.want)
		}
	}
}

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
	Stack(0, 0, 100, 200, 1) // must not panic or reach the OS
	Raise(0)
	if _, _, ok := WorkArea(0, 400); ok {
		t.Error("WorkArea with no window reported a work area")
	}
}
