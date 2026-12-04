package app

import "testing"

func TestHasLatin(t *testing.T) {
	cases := map[string]bool{
		"filmmaker camera":  true,
		"فيديو طويل":        false,
		"FrameForge كاميرا": true,
		"":                  false,
		"١٢٣":               false,
	}
	for in, want := range cases {
		if got := hasLatin(in); got != want {
			t.Errorf("hasLatin(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestTranslateKeywordsLeavesEnglishAlone(t *testing.T) {
	if got := translateKeywords("hand typing laptop"); got != "" {
		t.Fatalf("English keywords must not be translated, got %q", got)
	}
	if got := translateKeywords(""); got != "" {
		t.Fatalf("empty keywords must return empty, got %q", got)
	}
}

func TestParseTranslateResponse(t *testing.T) {
	body := []byte(`[[["camera ","كاميرا ",null,null,10],["shot","لقطة",null,null,3]],null,"ar"]`)
	got, err := parseTranslateResponse(body)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got != "camera shot" {
		t.Fatalf("got %q, want %q", got, "camera shot")
	}
	if _, err := parseTranslateResponse([]byte(`{}`)); err == nil {
		t.Fatal("expected an error for a malformed response")
	}
}
