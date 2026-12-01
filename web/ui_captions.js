// Captions: the dashboard controls (global settings and per-project override),
// a live preview and a real ffmpeg preview frame.
(() => {
  const KEYS = {
    style: "caption_style", font: "caption_font", size: "caption_font_size",
    color: "caption_color", highlight: "caption_highlight",
    outline_color: "caption_outline_color", outline_width: "caption_outline_width",
    box_color: "caption_box_color", box_opacity: "caption_box_opacity",
    position: "caption_position", animation: "caption_animation",
    uppercase: "caption_uppercase", bold: "caption_bold",
  };
  const DEFAULTS = {
    style: "karaoke", font: "", size: 0, color: "#FFFFFF", highlight: "#FFD400",
    outline_color: "#000000", outline_width: 3, box_color: "#000000", box_opacity: 60,
    position: "bottom", animation: "auto", uppercase: false, bold: true,
  };
  const FRAME = { vertical: [1280, 720], horizontal: [720, 1280], square: [720, 720] }; // [h, w]
  const SAMPLE = ["هذا", "مثال", "على", "شكل", "الكابشن"];

  const sel = (root, mode, key) =>
    root.querySelector(mode === "set" ? `[data-set="${KEYS[key]}"]` : `[data-cap="${key}"]`);

  function readCfg(root, mode) {
    const c = { ...DEFAULTS };
    for (const k of Object.keys(KEYS)) {
      const el = sel(root, mode, k);
      if (!el) continue;
      if (el.type === "checkbox") c[k] = el.checked;
      else if (el.type === "number" || el.type === "range") c[k] = parseFloat(el.value) || 0;
      else c[k] = el.value;
    }
    return c;
  }

  function writeCfg(root, mode, c) {
    for (const k of Object.keys(KEYS)) {
      const el = sel(root, mode, k);
      if (!el || c[k] === undefined) continue;
      if (el.type === "checkbox") el.checked = !!c[k];
      else el.value = c[k];
    }
  }

  function hexA(hex, a) {
    const m = /^#([0-9a-f]{2})([0-9a-f]{2})([0-9a-f]{2})$/i.exec(hex || "");
    if (!m) return `rgba(0,0,0,${a})`;
    return `rgba(${parseInt(m[1], 16)},${parseInt(m[2], 16)},${parseInt(m[3], 16)},${a})`;
  }

  // The live preview is an approximation in CSS; the real one comes from ffmpeg.
  function paintLive(box, c, orient) {
    const [H, W] = FRAME[orient] || FRAME.vertical;
    const cssW = W >= H ? 260 : 170;
    const cssH = Math.round(cssW * H / W);
    const k = cssH / H;
    box.style.width = cssW + "px";
    box.style.height = cssH + "px";
    const px = Math.max(8, Math.round((c.size > 0 ? c.size : H * 0.055) * k));
    const word = c.style === "word";
    const words = word ? [SAMPLE[1]] : SAMPLE;
    const hl = c.style === "karaoke" ? 1 : -1;
    const text = words.map((w, i) => {
      const t = c.uppercase ? w.toUpperCase() : w;
      return i === hl ? `<span style="color:${c.highlight}">${t}</span>` : t;
    }).join(" ");
    const cap = box.querySelector(".cap-live-text");
    const s = cap.style;
    s.fontSize = px + "px";
    s.fontFamily = c.font ? `"${c.font}", sans-serif` : "sans-serif";
    s.fontWeight = c.bold ? "800" : "400";
    s.color = c.color;
    s.top = s.bottom = "auto";
    s.transform = "none";
    if (c.position === "top") s.top = "10%";
    else if (c.position === "middle") { s.top = "50%"; s.transform = "translateY(-50%)"; }
    else s.bottom = "10%";
    if (c.style === "box") {
      s.background = hexA(c.box_color, Math.max(0, Math.min(100, c.box_opacity)) / 100);
      s.padding = Math.round(14 * k * 2) + "px";
      s.webkitTextStroke = "0";
      s.textShadow = "none";
    } else {
      s.background = "none";
      s.padding = "0";
      const w = Math.max(0, c.outline_width) * k * 1.4;
      s.webkitTextStroke = w ? `${w}px ${c.outline_color}` : "0";
      s.paintOrder = "stroke fill";
      s.textShadow = "none";
    }
    cap.innerHTML = text;
    const anim = c.animation === "auto" ? (word ? "pop" : "none") : c.animation;
    cap.className = "cap-live-text";
    void cap.offsetWidth; // restart the animation
    if (anim !== "none") cap.classList.add("cap-anim-" + anim);
    cap.dataset.anim = anim;
  }

  function liveBox() {
    const box = document.createElement("div");
    box.className = "cap-live";
    box.innerHTML = '<div class="cap-live-text"></div>';
    return box;
  }

  async function realPreview(img, note, body) {
    note.textContent = "بيتجهز...";
    try {
      const r = await fetch("/api/captions/preview", {
        method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
      });
      if (!r.ok) throw new Error((await r.text()).trim() || r.statusText);
      const blob = await r.blob();
      if (img.dataset.url) URL.revokeObjectURL(img.dataset.url);
      img.dataset.url = URL.createObjectURL(blob);
      img.src = img.dataset.url;
      img.classList.remove("hidden");
      note.textContent = "";
    } catch (e) { note.textContent = e.message; }
  }

  function previewBlock(idPrefix) {
    const wrap = document.createElement("div");
    wrap.className = "cap-preview";
    wrap.innerHTML = `<div class="cap-previews">
        <div><div class="muted">معاينة سريعة</div><div class="cap-live-holder"></div></div>
        <div><div class="muted">معاينة حقيقية (نفس الـ ffmpeg)</div>
          <img class="cap-real hidden" alt="caption preview"><div class="muted cap-real-note"></div></div>
      </div>
      <button type="button" class="btn small secondary cap-real-btn">اعرض المعاينة الحقيقية</button>`;
    const live = liveBox();
    wrap.querySelector(".cap-live-holder").appendChild(live);
    return { wrap, live, img: wrap.querySelector(".cap-real"), note: wrap.querySelector(".cap-real-note"),
      btn: wrap.querySelector(".cap-real-btn") };
  }

  // ---- global settings group ----
  const group = document.querySelector("#cap-group");
  if (group) {
    const pv = previewBlock("g");
    document.querySelector("#cap-preview-slot").appendChild(pv.wrap);
    const orient = () => (document.querySelector('[data-set="orientation"]') || {}).value || "vertical";
    const refresh = () => paintLive(pv.live, readCfg(group, "set"), orient());
    group.addEventListener("input", refresh);
    group.addEventListener("change", refresh);
    document.addEventListener("fonts-loaded", refresh);
    pv.btn.onclick = () => realPreview(pv.img, pv.note, { captions: readCfg(group, "set"), orientation: orient() });
    // settings are filled in asynchronously; repaint once they are there
    new MutationObserver(refresh).observe(document.querySelector("#view-settings"), { attributes: true, attributeFilter: ["class"] });
    setTimeout(refresh, 600);
    setTimeout(refresh, 2000);
    refresh();
  }

  // ---- per-project override ----
  const body = document.querySelector("#p-cap-body");
  const state = document.querySelector("#p-cap-state");
  if (group && body) {
    const controls = document.querySelector("#cap-controls").cloneNode(true);
    controls.removeAttribute("id");
    const rev = Object.fromEntries(Object.entries(KEYS).map(([k, v]) => [v, k]));
    controls.querySelectorAll("[data-set]").forEach((el) => {
      el.dataset.cap = rev[el.dataset.set];
      el.removeAttribute("data-set");
    });
    body.appendChild(controls);
    const pv = previewBlock("p");
    body.appendChild(pv.wrap);
    const bar = document.createElement("div");
    bar.className = "row";
    bar.style.marginTop = "12px";
    bar.innerHTML = `<button type="button" class="btn small" id="p-cap-save">حفظ لهذا الفيديو</button>
      <button type="button" class="btn small secondary" id="p-cap-reset">رجوع للإعدادات العامة</button>
      <span class="muted" id="p-cap-msg"></span>`;
    body.appendChild(bar);

    let loadedFor = null;
    const orient = () => "vertical";
    const refresh = () => paintLive(pv.live, readCfg(body, "cap"), (currentProject && currentProject.style && currentProject.style.orientation) || (document.querySelector('[data-set="orientation"]') || {}).value || orient());
    body.addEventListener("input", refresh);
    body.addEventListener("change", refresh);

    function syncFonts() {
      const src = document.querySelector("#cap-group .cap-font");
      const dst = body.querySelector(".cap-font");
      if (src && dst) { const keep = dst.value; dst.innerHTML = src.innerHTML; dst.value = keep; }
    }
    document.addEventListener("fonts-loaded", syncFonts);

    async function loadProj() {
      if (!currentProject) return;
      const id = currentProject.id;
      loadedFor = id;
      try {
        const f = await api("/api/fonts");
        const dst = body.querySelector(".cap-font");
        dst.innerHTML = `<option value="">تلقائي (حسب لغة السكريبت)</option>` +
          f.fonts.map((x) => `<option value="${x.family}">${x.family}</option>`).join("");
        const r = await api(`/api/projects/${id}/captions`);
        writeCfg(body, "cap", r.effective);
        state.textContent = r.override ? "(مخصص لهذا الفيديو)" : "(بيستخدم الإعدادات العامة)";
        refresh();
      } catch (e) { state.textContent = ""; }
    }
    setInterval(() => {
      if (currentProject && currentProject.id !== loadedFor &&
          !document.querySelector("#view-project").classList.contains("hidden")) loadProj();
    }, 400);

    const msg = document.querySelector("#p-cap-msg");
    document.querySelector("#p-cap-save").onclick = async () => {
      if (!currentProject) return;
      try {
        await api(`/api/projects/${currentProject.id}/captions`, {
          method: "PUT", headers: { "Content-Type": "application/json" },
          body: JSON.stringify(readCfg(body, "cap")),
        });
        toast("اتحفظ الكابشن للفيديو ده، دوس تشغيل عشان يتطبق");
        await openProject(currentProject.id);
        await loadProj();
      } catch (e) { msg.textContent = e.message; }
    };
    document.querySelector("#p-cap-reset").onclick = async () => {
      if (!currentProject) return;
      try {
        await api(`/api/projects/${currentProject.id}/captions`, { method: "DELETE" });
        toast("رجع للإعدادات العامة");
        await openProject(currentProject.id);
        await loadProj();
      } catch (e) { msg.textContent = e.message; }
    };
    pv.btn.onclick = () => realPreview(pv.img, pv.note, {
      project_id: currentProject ? currentProject.id : "", captions: readCfg(body, "cap"),
    });
  }
})();
