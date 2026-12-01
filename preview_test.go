package main

import "testing"

func TestPreviewSize(t *testing.T) {
	if w, h := previewSize(1080, 1920); w != 360 || h != 640 {
		t.Fatalf("%d %d", w, h)
	}
	if w, h := previewSize(1920, 1080); w != 640 || h != 360 {
		t.Fatalf("%d %d", w, h)
	}
	if w, h := previewSize(1080, 1080); w != 360 || h != 360 {
		t.Fatalf("%d %d", w, h)
	}
}

func TestPreviewRendersWithoutKeys(t *testing.T) {
	st, h := newTestServer(t)
	p, _ := st.newProject("t", "one\ntwo")
	p.Scenes = []*Scene{{Text: "hello there"}, {Text: "second scene", Length: 4}}
	base := "/api/projects/" + p.ID
	r := call(h, "POST", base+"/scenes/0/preview", "")
	if r.Code != 200 {
		t.Fatalf("scene preview: %d %s", r.Code, r.Body.String())
	}
	r = call(h, "POST", base+"/preview", "")
	if r.Code != 200 {
		t.Fatalf("full preview: %d %s", r.Code, r.Body.String())
	}
	if p.Status != "draft" && p.Status != "" {
		t.Fatalf("preview must not change status, got %q", p.Status)
	}
	if r := call(h, "POST", base+"/scenes/9/preview", ""); r.Code != 400 {
		t.Fatalf("bad scene must be 400, got %d", r.Code)
	}
	st.mu.Lock()
	p.Status = "rendering"
	st.mu.Unlock()
	if r := call(h, "POST", base+"/preview", ""); r.Code != 400 && r.Code != 409 {
		t.Fatalf("busy project: %d", r.Code)
	}
}
