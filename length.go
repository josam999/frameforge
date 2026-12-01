package main

// sceneDur is how long a scene's visual track plays: the narration plus a
// short tail, at least 3 seconds. A per-scene Length (seconds) raises that
// floor, so b-roll can run longer than the voice. It never cuts narration.
func sceneDur(sc *Scene) float64 {
	d := sc.Duration + 0.35
	if d < 3 {
		d = 3
	}
	if sc.Length > d {
		d = sc.Length
	}
	return d
}
