package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestModelsRankedAndVoiceFlags(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			fmt.Fprint(w, `[{"model_id":"eleven_flash_v2_5","name":"Flash","can_do_text_to_speech":true,"languages":[{}],"maximum_text_length_per_request":40000,"model_rates":{"character_cost_multiplier":0.5}},
{"model_id":"eleven_multilingual_sts_v2","name":"STS","can_do_text_to_speech":false},
{"model_id":"eleven_multilingual_v2","name":"Multi","can_do_text_to_speech":true,"languages":[{},{}],"maximum_text_length_per_request":10000,"model_rates":{"character_cost_multiplier":1}},
{"model_id":"eleven_v3","name":"v3","can_do_text_to_speech":true,"languages":[{}],"maximum_text_length_per_request":5000,"model_rates":{"character_cost_multiplier":1}},
{"model_id":"brand_new","name":"New","can_do_text_to_speech":true}]`)
		case "/user/subscription":
			fmt.Fprint(w, `{"tier":"free"}`)
		case "/voices":
			fmt.Fprint(w, `{"voices":[{"voice_id":"a","name":"Alice","category":"premade","labels":{"gender":"female","accent":"british"}},
{"voice_id":"b","name":"Nadia","category":"professional","labels":{"gender":"female"}},
{"voice_id":"c","name":"Odd","category":"premade"}]}`)
		}
	}))
	defer srv.Close()
	old := elBase
	elBase = srv.URL
	defer func() { elBase = old }()

	m, err := listModels("K1")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, x := range m {
		ids = append(ids, x.ID)
	}
	if got := strings.Join(ids, ","); got != "eleven_v3,eleven_multilingual_v2,eleven_flash_v2_5,brand_new" {
		t.Fatalf("order/filter wrong: %s", got)
	}
	if bestModel("K1") != "eleven_v3" {
		t.Fatalf("best model: %s", bestModel("K1"))
	}
	s := Settings{ElevenLabsAPIKey: "K1"}
	if resolveModel(s) != "eleven_v3" {
		t.Fatal("auto must pick the best")
	}
	s.ElevenLabsModel = "eleven_flash_v2_5"
	if resolveModel(s) != "eleven_flash_v2_5" {
		t.Fatal("explicit choice must win")
	}
	if resolveModel(Settings{}) != fallbackElevenModel {
		t.Fatal("no key must use the fallback model")
	}

	v, err := listVoices("K1")
	if err != nil || len(v) != 3 {
		t.Fatalf("%v %v", v, err)
	}
	if v[0].Gender != "female" || v[0].Paid || v[0].Accent != "british" {
		t.Fatalf("premade voice: %+v", v[0])
	}
	if !v[1].Paid {
		t.Fatalf("professional voice must be tagged paid on the free plan: %+v", v[1])
	}
	if v[2].Gender != "unknown" {
		t.Fatalf("missing gender: %+v", v[2])
	}
	if voiceNeedsPaid("professional", "creator") {
		t.Fatal("paid plans are not flagged")
	}
}

func TestTTSModelFallbackAndBody(t *testing.T) {
	var calls atomic.Int32
	var models []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		b := make([]byte, 400)
		n, _ := r.Body.Read(b)
		body := string(b[:n])
		if strings.Contains(body, `"model_id":"bad_model"`) {
			models = append(models, "bad_model")
			http.Error(w, "no such model", 400)
			return
		}
		if strings.Contains(body, "eleven_multilingual_v2") {
			models = append(models, "eleven_multilingual_v2")
		}
		w.Write([]byte("mp3"))
	}))
	defer srv.Close()
	old := elBase
	elBase = srv.URL
	defer func() { elBase = old }()
	out := filepath.Join(t.TempDir(), "a.mp3")
	used, err := elevenLabsTTS("hi", "K", "v", "bad_model", out)
	if err != nil || used != fallbackElevenModel {
		t.Fatalf("used=%s err=%v", used, err)
	}
	if b, _ := os.ReadFile(out); string(b) != "mp3" {
		t.Fatal("fallback audio not written")
	}
	if strings.Join(models, ",") != "bad_model,eleven_multilingual_v2" {
		t.Fatalf("calls: %v", models)
	}
	// a 402 (paid voice) must not trigger a model retry
	calls.Store(0)
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "paid_plan_required", 402)
	}))
	defer srv2.Close()
	elBase = srv2.URL
	if _, err := elevenLabsTTS("hi", "K", "v", "eleven_v3", out); err == nil || calls.Load() != 1 {
		t.Fatalf("402 must be returned after one call, calls=%d err=%v", calls.Load(), err)
	}
}
