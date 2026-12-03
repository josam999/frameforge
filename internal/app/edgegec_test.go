package app

import "testing"

// Reference vector produced by the published client for the ticks string
// 134099220000000000 (unix 1765448400 in the 5-minute window).
func TestEdgeGECVector(t *testing.T) {
	got := edgeGECFor(134099220000000000)
	want := "2951CDEB7F99527B-94DE8ACD6E6FD9E7A07F1AFCA042E022016E5AC27C2E7CEF7E0277C700E37DF4"
	if got != want {
		t.Fatalf("gec mismatch:\n got %s\nwant %s", got, want)
	}
}
