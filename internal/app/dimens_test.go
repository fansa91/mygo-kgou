package app

import "testing"

// TestPickLayout locks the viewport thresholds that decide how roomy the
// content is. The shell (a.phone) is separate: a landscape phone and an
// iPad keep the phone's tab bar but get the tablet's spread-out sizes.
func TestPickLayout(t *testing.T) {
	cases := []struct {
		name  string
		phone bool
		w     float32
		want  layoutMode
	}{
		{"narrow phone", true, 320, layoutPhone},
		{"common phone", true, 390, layoutPhone},
		{"wide upright phone", true, 430, layoutPhone},
		{"just below tablet", true, 699, layoutPhone},
		{"landscape phone", true, 844, layoutTablet},
		{"small tablet", true, 768, layoutTablet},
		{"large tablet", true, 1194, layoutTablet},
		{"desktop narrow", false, 880, layoutDesktop},
		{"desktop wide", false, 2560, layoutDesktop},
		// A desktop is a desktop however small its window gets: the shell
		// brings its own sidebar and bars, independent of the threshold.
		{"desktop very narrow", false, 400, layoutDesktop},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := pickLayout(tc.phone, tc.w); got != tc.want {
				t.Errorf("pickLayout(phone=%v, w=%v) = %d, want %d", tc.phone, tc.w, got, tc.want)
			}
		})
	}
}

// TestDetailSizesTrackLayout checks that the tablet gets a cover between
// the phone's and the desktop's, so a landscape phone does not keep the
// upright phone's small cover on a wide screen.
func TestDetailSizesTrackLayout(t *testing.T) {
	a := &app{}
	cases := []struct {
		mode             layoutMode
		cover, gap, name float32
	}{
		{layoutPhone, 120, 16, 21},
		{layoutTablet, 168, 22, 25},
		{layoutDesktop, 212, 28, 30},
	}
	for _, tc := range cases {
		a.curLayout = tc.mode
		if got := a.detailCoverSize(); got != tc.cover {
			t.Errorf("mode %d cover = %v, want %v", tc.mode, got, tc.cover)
		}
		if got := a.detailGap(); got != tc.gap {
			t.Errorf("mode %d gap = %v, want %v", tc.mode, got, tc.gap)
		}
		if got := a.detailNameSize(); got != tc.name {
			t.Errorf("mode %d name = %v, want %v", tc.mode, got, tc.name)
		}
	}
	a.curLayout = layoutTablet
	if !(a.detailCoverSize() > 120 && a.detailCoverSize() < 212) {
		t.Error("tablet cover should sit between the phone's and the desktop's")
	}
}
