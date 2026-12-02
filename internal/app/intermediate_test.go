package app

import "testing"

func TestIntermediateClipEncode(t *testing.T) {
	for _, prof := range []string{"phone", "low", "high"} {
		pf := Settings{PerformanceProfile: prof}.perf()
		in := pf.intermediate()
		if in.preset != "ultrafast" || in.crf > 16 {
			t.Errorf("%s: intermediate = %+v", prof, in)
		}
		if in.maxH != pf.maxH || in.fps != pf.fps || in.threads != pf.threads {
			t.Errorf("%s: intermediate must keep size, fps and threads", prof)
		}
	}
}
