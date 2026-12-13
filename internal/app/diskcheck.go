package app

import (
	"fmt"
	"os"
)

// minRenderHeadroom is the room a render needs on top of the project's own
// media: the clips, the narration, the mixed video and the branding segments
// all live next to the sources.
const minRenderHeadroom = 64 << 20

// checkDisk refuses a render that cannot possibly fit, with a message that
// names the disk instead of an ffmpeg exit code. It returns "" when there is
// room or when the platform cannot tell.
func (st *Store) checkDisk(p *Project) string {
	free, err := freeBytes(st.dir)
	if err != nil || free == 0 {
		return ""
	}
	var media uint64
	st.mu.Lock()
	entries, _ := os.ReadDir(p.dir)
	st.mu.Unlock()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if fi, err := e.Info(); err == nil {
			media += uint64(fi.Size())
		}
	}
	need := media*2 + minRenderHeadroom
	if free >= need {
		return ""
	}
	return fmt.Sprintf("الذاكرة على الجهاز خلصت: فاضي %.0f ميجا، والرندر ده محتاج حوالي %.0f ميجا. "+
		"فضّي مساحة (مشاريع قديمة أو برامج تانية) وشغّله تاني؛ مفيش حاجة ضاعت.",
		float64(free)/(1<<20), float64(need)/(1<<20))
}
