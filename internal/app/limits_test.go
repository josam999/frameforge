package app

import (
	"fmt"
	"strings"
	"testing"
)

func TestProjectBodyCap(t *testing.T) {
	st, h := newTestServer(t)
	before := len(st.Projects)
	huge := `{"title":"x","script":"` + strings.Repeat("a", 2<<20) + `"}`
	if rec := call(h, "POST", "/api/projects", huge); rec.Code != 413 {
		t.Fatalf("a 2MB script body must be refused with 413, got %d: %s", rec.Code, rec.Body.String())
	}
	if len(st.Projects) != before {
		t.Fatal("a refused body must not create a project")
	}
}

func TestBatchItemCap(t *testing.T) {
	st, h := newTestServer(t)
	before := len(st.Projects)
	var items []string
	for i := 0; i < maxBatchItems+1; i++ {
		items = append(items, fmt.Sprintf(`{"title":"b%d","script":"x"}`, i))
	}
	rec := call(h, "POST", "/api/batch", `{"items":[`+strings.Join(items, ",")+`]}`)
	if rec.Code != 400 {
		t.Fatalf("%d items must be refused, got %d", maxBatchItems+1, rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "limit") {
		t.Fatalf("the error must name the limit: %s", rec.Body.String())
	}
	if len(st.Projects) != before {
		t.Fatalf("a refused batch must create nothing, created %d", len(st.Projects)-before)
	}
}

func TestBatchTooBigForQueue(t *testing.T) {
	// a store with no worker: nothing drains the queue, so the room check is
	// deterministic (and the queue field is never reassigned under the worker)
	st := idleStore(t)
	for i := 0; i < queueSize-3; i++ {
		st.queue <- &Project{}
	}
	items := make([]batchItem, 4)
	for i := range items {
		items[i] = batchItem{Title: "x", Script: "y"}
	}
	_, err := st.enqueueBatch(items)
	if err == nil || !strings.Contains(err.Error(), "room") {
		t.Fatalf("a batch bigger than the queue room must fail before creating: %v", err)
	}
}

func TestSceneCap(t *testing.T) {
	p := &Project{Script: strings.Repeat("line\n", maxScenes+50)}
	err := planByLines(p, false)
	if err == nil || !strings.Contains(err.Error(), "split") {
		t.Fatalf("a script over %d scenes must fail with a split hint: %v", maxScenes, err)
	}
}

func TestNormalSizesUnaffected(t *testing.T) {
	st, h := newTestServer(t)
	rec := call(h, "POST", "/api/projects", `{"title":"ok","script":"a\nb\nc"}`)
	if rec.Code != 200 {
		t.Fatalf("a normal project must pass: %d", rec.Code)
	}
	var items []string
	for i := 0; i < 3; i++ {
		items = append(items, `{"title":"b","script":"x"}`)
	}
	if rec := call(h, "POST", "/api/batch", `{"items":[`+strings.Join(items, ",")+`]}`); rec.Code != 200 {
		t.Fatalf("a normal batch must pass: %d", rec.Code)
	}
	if len(st.Projects) != 4 {
		t.Fatalf("want 4 projects, got %d", len(st.Projects))
	}
}

func TestCancelStopsRender(t *testing.T) {
	st, _ := newTestServer(t)
	p, _ := st.newProject("t", "a\nb")
	p.Scenes = []*Scene{{Text: "a"}, {Text: "b"}}
	p.cancelReq = true
	out, err := st.renderOnce(p, renderOpts{})
	if err != nil || out != "" {
		t.Fatalf("a cancelled render must return early: %q %v", out, err)
	}
}
