package platform

import "testing"

func TestTheWindowSuitsTheScreen(t *testing.T) {
	for screen, want := range map[[2]int][2]int{
		{2560, 1440}: {1920, 1200}, // 4K at 150 %
		{3840, 2160}: {1920, 1200},
		{1920, 1080}: {1440, 918},
		{1512, 982}:  {1280, 834}, // a small laptop of Apple
		{1366, 768}:  {1280, 729},
		{800, 600}:   {960, 640}, // smaller than the app can be
	} {
		if w, h := windowSize(screen[0], screen[1]); w != want[0] || h != want[1] {
			t.Error(screen, w, h)
		}
	}
}
