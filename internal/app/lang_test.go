package app

import "testing"

func TestLanguagesEndpointAndNoTranslate(t *testing.T) {
	_, h := newTestServer(t)
	r := call(h, "GET", "/api/languages", "")
	if r.Code != 200 {
		t.Fatalf("languages: %d", r.Code)
	}
	if r := call(h, "POST", "/api/projects/x/translate", `{"langs":["es"]}`); r.Code == 200 {
		t.Fatalf("translate endpoint must be gone, got %d", r.Code)
	}
	if _, ok := langByCode("ar"); !ok {
		t.Fatal("ar missing")
	}
}
