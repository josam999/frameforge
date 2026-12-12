const $ = (s) => document.querySelector(s);
const views = ["projects", "new", "project", "settings"];
let currentProject = null;
let pollTimer = null;

function show(view) {
  views.forEach((v) => $("#view-" + v).classList.toggle("hidden", v !== view));
  document.querySelectorAll("nav button").forEach((b) =>
    b.classList.toggle("active", b.dataset.view === view));
  if (view !== "project" && pollTimer) { clearInterval(pollTimer); pollTimer = null; }
  // the project view keeps its own hash (#project=<id>), set by openProject
  if (view !== "project") location.hash = view;
}

document.querySelectorAll("nav button").forEach((b) =>
  b.addEventListener("click", () => {
    if (b.dataset.view === "projects") loadProjects();
    if (b.dataset.view === "settings") loadSettings();
    if (b.dataset.view === "new") loadStyles();
    show(b.dataset.view);
  }));

function toast(msg) {
  const t = document.createElement("div");
  t.className = "toast";
  t.innerHTML = `<svg class="ic ic-sm"><use href="#i-check"/></svg><span></span>`;
  t.querySelector("span").textContent = msg;
  document.body.appendChild(t);
  setTimeout(() => t.remove(), 2800);
}

const icon = (name, cls = "ic") => `<svg class="${cls}"><use href="#i-${name}"/></svg>`;

async function api(path, opts) {
  const r = await fetch(path, opts);
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

const STATUS_AR = {
  draft: "مسودة", queued: "في الطابور", planning: "التخطيط...", assets: "جلب المقاطع...",
  voice: "توليد الصوت...", rendering: "المونتاج...", done: "جاهز", failed: "فشل",
};
const working = (s) => ["queued", "planning", "assets", "voice", "rendering"].includes(s);

function badge(status) {
  const cls = working(status) ? "working" : status;
  return `<span class="badge ${cls}">${STATUS_AR[status] || status}</span>`;
}

function skeletons(n = 3) {
  return Array.from({ length: n }, () =>
    `<div class="skel"><div class="box thumb"></div><div class="box line"></div><div class="box line short"></div></div>`).join("");
}

async function loadProjects() {
  const el = $("#projects-list");
  el.innerHTML = skeletons();
  const list = await api("/api/projects");
  const sub = $("#projects-sub");
  if (sub) sub.textContent = list.length
    ? `${list.length} مشروع · كل فيديو من سكريبت لفيديو جاهز للنشر.`
    : "كل فيديو من سكريبت لفيديو جاهز للنشر.";
  if (!list.length) {
    el.innerHTML = `<div class="empty">${icon("film", "ic")}
      <div><b>لسه مفيش مشاريع</b><div>ابدأ بسكريبت صغير وجرّب المشروع كله في دقيقة.</div></div>
      <button class="btn small" id="empty-new">${icon("plus", "ic ic-sm")} مشروع جديد</button></div>`;
    const b = el.querySelector("#empty-new");
    if (b) b.onclick = () => show("new");
    return;
  }
  el.innerHTML = "";
  list.forEach((p) => {
    const c = document.createElement("div");
    c.className = "card";
    const thumb = p.thumb
      ? (p.thumb_kind === "video"
        ? `<video src="${p.thumb}" muted preload="metadata"></video>`
        : `<img src="${p.thumb}" alt="">`)
      : `<div class="ph">${icon("film")}</div>`;
    c.innerHTML = `<div class="thumb">${thumb}</div>
      <div class="body"><h3></h3>
      <div class="meta"><span>${p.scenes} مشهد</span>${badge(p.status)}</div></div>`;
    c.querySelector("h3").textContent = p.title;
    c.onclick = () => openProject(p.id);
    el.appendChild(c);
  });
}

async function openProject(id) {
  const p = await api("/api/projects/" + id);
  currentProject = p;
  renderProject(p);
  show("project");
  location.hash = "project=" + id;
  if (pollTimer) clearInterval(pollTimer);
  if (working(p.status)) {
    pollTimer = setInterval(async () => {
      const np = await api("/api/projects/" + id);
      renderProject(np);
      if (!working(np.status)) { clearInterval(pollTimer); pollTimer = null; }
    }, 2000);
  }
}

const STAGES = ["planning", "assets", "voice", "clips", "mix", "brand"];
const STAGE_AR = { planning: "تخطيط", assets: "مقاطع", voice: "صوت", clips: "مشاهد", mix: "مونتاج", brand: "براندينج" };
// text inside a stage chip: counts, how many came from the cache, % of the long pass
function stageText(s) {
  let t = STAGE_AR[s.name];
  if (s.state === "skipped") return t + " (اتخطى)";
  if (s.total > 1 && s.state !== "pending") t += ` ${s.done}/${s.total}`;
  if (s.name === "mix" && s.state === "active" && s.pct > 0) t += ` ${s.pct}%`;
  if (s.reused > 0 && s.total > 1) t += ` · ${s.reused} من الكاش`;
  else if (s.reused > 0 && s.state === "done") t += " · من الكاش";
  return t;
}
function renderProgress(p) {
  const bar = $("#p-progress"), err = $("#p-error"), chips = $("#p-stages"), note = $("#p-stage-note");
  const stages = p.stages && p.stages.length ? p.stages
    : STAGES.map((n) => ({ name: n, state: "pending", done: 0, total: 0, reused: 0, pct: 0 }));
  const busy = working(p.status);
  const stopped = !busy && p.status !== "done" && stages.some((s) => s.state === "stopped" || s.state === "failed");
  const show = busy || stopped;
  bar.classList.toggle("hidden", !show);
  $("#p-progress-bar").style.width = (show ? Math.max(p.percent || 0, busy ? 4 : 0) : 0) + "%";
  chips.classList.toggle("hidden", !show);
  chips.innerHTML = stages.map((s) => {
    const cls = s.state === "done" || s.state === "skipped" ? "past" : s.state === "active" ? "active"
      : s.state === "stopped" || s.state === "failed" ? "stopped" : "";
    return `<span class="stage ${cls}" data-stage="${s.name}" data-state="${s.state}"><span class="dot"></span>${stageText(s)}</span>`;
  }).join("");
  note.classList.toggle("hidden", !show);
  if (busy) {
    const cur = stages.find((s) => s.state === "active");
    note.textContent = (p.percent || 0) + "% خلصت" + (cur ? " · دلوقتي: " + STAGE_AR[cur.name] : "");
  } else if (stopped) {
    const cur = stages.find((s) => s.state === "stopped" || s.state === "failed");
    note.textContent = "وقفت عند: " + STAGE_AR[cur.name] + ". اللي خلص متخزن، دوس تشغيل وهتكمل من عنده.";
  }
  const msg = p.status === "failed" && p.error ? "حصل خطأ: " + p.error : p.status === "done" && p.warning ? "تنبيه: " + p.warning : "";
  err.classList.toggle("hidden", !msg);
  err.innerHTML = msg ? icon("alert", "ic") + "<div></div>" : "";
  if (msg) err.querySelector("div").textContent = msg;
}

function renderProject(p) {
  renderProgress(p);
  $("#p-title").textContent = p.title;
  const st = $("#p-status");
  st.className = "badge " + (working(p.status) ? "working" : p.status);
  st.textContent = STATUS_AR[p.status] || p.status;
  $("#run-btn").disabled = working(p.status);
  $("#cancel-btn").classList.toggle("hidden", !working(p.status));
  $("#rename-btn").disabled = working(p.status);
  const ss = $("#style-select");
  ss.disabled = working(p.status);
  $("#p-style-name").textContent = p.style_name ? "الستايل: " + p.style_name : "";
  $("#delete-btn").disabled = working(p.status);
  $("#add-scene-btn").disabled = working(p.status);
  const dl = $("#download-link");
  if (p.output_url) { dl.classList.remove("hidden"); dl.href = p.output_url; }
  else dl.classList.add("hidden");
  const sl = $("#srt-link");
  if (p.srt_url) { sl.classList.remove("hidden"); sl.href = p.srt_url; }
  else sl.classList.add("hidden");
  const logWrap = $("#p-log-wrap");
  if (p.log && p.log.length) {
    logWrap.classList.remove("hidden");
    $("#p-log").textContent = p.log.slice(-40).join("\n");
  } else logWrap.classList.add("hidden");

  const sc = $("#p-scenes");
  sc.innerHTML = "";
  // (the cards below are built from a template, so their controls carry aria-labels)
  (p.scenes || []).forEach((s, i) => {
    const d = document.createElement("div");
    d.className = "scene";
    const media = s.media_url
      ? (s.media_kind === "video"
        ? `<video src="${s.media_url}" controls muted preload="metadata"></video>`
        : `<img src="${s.media_url}" alt="">`)
      : `<div class="ph">${icon("image", "ic-lg")}</div>`;
    d.innerHTML = `<div class="media">${media}</div>
      <div>
        <div class="num"><b>مشهد ${i + 1}</b>${s.duration ? `<span>${s.duration.toFixed(1)} ث</span>` : ""}</div>
        <textarea class="text-edit" rows="2" aria-label="نص المشهد"></textarea>
        <div class="row">
          <button class="btn small secondary text-save">${icon("save", "ic ic-sm")} حفظ النص</button>
          <button class="btn small secondary icon-only up" title="فوق">${icon("arrow-up", "ic ic-sm")}</button>
          <button class="btn small secondary icon-only down" title="تحت">${icon("arrow-down", "ic ic-sm")}</button>
          <button class="btn small secondary prev">${icon("eye", "ic ic-sm")} معاينة</button>
          <button class="btn small secondary del">${icon("trash", "ic ic-sm")} حذف</button>
        </div>
        <div class="row">
          <input class="kw" type="text" value="" placeholder="كلمات البحث (إنجليزي)" aria-label="كلمات البحث للمشهد">
          <button class="btn small secondary kw-save">${icon("refresh", "ic ic-sm")} إعادة البحث</button>
        </div>
        <div class="row">
          <input class="voice" list="voice-list" type="text" value="" placeholder="Voice ID لهذا المشهد (اختياري)" aria-label="معرّف الصوت لهذا المشهد">
          <button class="btn small secondary voice-save">${icon("mic", "ic ic-sm")} حفظ الصوت</button>
        </div>
        <div class="row">
          <input class="len" type="number" min="0" max="120" step="0.5" value="" placeholder="مدة المشهد بالثواني (0 = تلقائي)" aria-label="مدة المشهد بالثواني">
          <button class="btn small secondary len-save">${icon("clock", "ic ic-sm")} حفظ المدة</button>
        </div>
        <div class="row">
          <input class="own-media" type="file" accept="video/*,image/*" aria-label="ملف من جهازك لهذا المشهد">
          <button class="btn small secondary own-save">${icon("upload", "ic ic-sm")} استخدم ملفي</button>
        </div>
      </div>`;
    const te = d.querySelector(".text-edit");
    te.value = s.text;
    const locked = working(p.status);
    d.querySelectorAll("button, input, textarea").forEach((el) => { el.disabled = locked; });
    const act = async (path, method, body, msg) => {
      try {
        await api(`/api/projects/${p.id}${path}`, {
          method,
          headers: { "Content-Type": "application/json" },
          body: body ? JSON.stringify(body) : undefined,
        });
        if (msg) toast(msg);
        openProject(p.id);
      } catch (e) { toast(e.message); }
    };
    d.querySelector(".text-save").onclick = () => act(`/scenes/${i}/text`, "POST", { text: te.value }, "اتحفظ النص");
    d.querySelector(".prev").onclick = (ev) => showPreview(ev.currentTarget, `/api/projects/${p.id}/scenes/${i}/preview`);
    d.querySelector(".up").onclick = () => act(`/scenes/${i}/move`, "POST", { dir: -1 });
    d.querySelector(".down").onclick = () => act(`/scenes/${i}/move`, "POST", { dir: 1 });
    d.querySelector(".del").onclick = () => { if (confirm("تحذف المشهد؟")) act(`/scenes/${i}`, "DELETE"); };
    const kw = d.querySelector(".kw");
    kw.value = s.keywords || "";
    d.querySelector(".kw-save").onclick = async () => {
      await api(`/api/projects/${p.id}/scenes/${i}/keywords`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ keywords: kw.value }),
      });
      toast("بيجيب مقطع جديد...");
      openProject(p.id);
    };
    const vi = d.querySelector(".voice");
    vi.value = s.voice_id || "";
    d.querySelector(".voice-save").onclick = async () => {
      await api(`/api/projects/${p.id}/scenes/${i}/voice`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ voice_id: vi.value }),
      });
      toast("اتحفظ، هيتطبق في التشغيل الجاي");
    };
    d.querySelector(".own-save").onclick = async () => {
      const f = d.querySelector(".own-media").files[0];
      if (!f) { toast("اختار فيديو أو صورة الأول"); return; }
      toast("بيترفع...");
      try {
        await api(`/api/projects/${p.id}/scenes/${i}/media?name=` + encodeURIComponent(f.name), { method: "POST", body: f });
        toast("اتحط في المشهد");
        openProject(p.id);
      } catch (e) { toast(e.message); }
    };
    const li = d.querySelector(".len");
    li.value = s.length || "";
    d.querySelector(".len-save").onclick = async () => {
      await api(`/api/projects/${p.id}/scenes/${i}/length`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ seconds: parseFloat(li.value) || 0 }),
      });
      toast("اتحفظت المدة، هتتطبق في التشغيل الجاي");
    };
    sc.appendChild(d);
  });
}

$("#trends-btn").onclick = async () => {
  const b = $("#trends-btn"), note = $("#trends-note"), list = $("#trends-list");
  b.disabled = true; note.textContent = "بهات...";
  list.innerHTML = "";
  try {
    const r = await api("/api/trends?geo=" + encodeURIComponent($("#trends-geo").value) +
      "&cat=" + encodeURIComponent($("#trends-cat").value));
    const items = r.topics || [];
    if (!items.length) { note.textContent = "مفيش تريندات وصلت دلوقتي، جرب بلد تاني أو بعد شوية."; b.disabled = false; return; }
    note.textContent = "الترتيب حسب حجم البحث. المواضيع الحساسة (حوادث، وفيات...) مخفية عن قصد.";
    items.forEach((t) => {
      const d = document.createElement("div");
      d.className = "row";
      d.style.justifyContent = "space-between";
      d.style.padding = "10px 0";
      d.style.borderTop = "1px solid var(--line)";
      const info = document.createElement("div");
      info.style.flex = "1 1 auto";
      const ttl = document.createElement("div");
      ttl.style.fontWeight = "700";
      ttl.textContent = t.title || "";
      info.appendChild(ttl);
      const CAT_AR = { economy: "اقتصاد", investing: "استثمار", technology: "تكنولوجيا", art: "فن", entertainment: "ترفيه", sports: "رياضة", science: "علوم", health: "صحة", lifestyle: "لايف ستايل", general: "عام" };
      const catAr = (t.categories || []).map((c) => CAT_AR[c] || c).join("، ");
      const tags = [catAr, t.traffic_label || ""].filter(Boolean).join(" · ");
      const meta = document.createElement("div");
      meta.className = "muted";
      meta.textContent = tags + (t.news_title ? " — " + t.news_title : "");
      info.appendChild(meta);
      d.appendChild(info);
      const w = document.createElement("button");
      w.className = "btn small secondary";
      w.textContent = "اكتب سكريبت";
      w.onclick = async () => {
        w.disabled = true; w.textContent = "بيكتب...";
        try {
          const rr = await api("/api/script", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ idea: t.title, seconds: parseInt($("#gen-seconds").value, 10), language: "ar" }),
          });
          $("#new-script").value = rr.script;
          if (!$("#new-title").value.trim()) $("#new-title").value = t.title.slice(0, 40);
          $("#gen-idea").value = t.title;
          $("#gen-note").textContent = rr.ai ? "اتكتب بـ Gemini عن: " + t.title + " — راجعه وعدّل." : "مفيش مفتاح Gemini شغال فده هيكل بسيط عن: " + t.title + " — عدّله بنفسك.";
          toast("السكريبت اتحط في الصندوق فوق");
        } catch (e) { toast(e.message); }
        w.disabled = false; w.textContent = "اكتب سكريبت";
      };
      d.appendChild(w);
      list.appendChild(d);
    });
  } catch (e) { note.textContent = ""; toast(e.message); }
  b.disabled = false;
};

$("#gen-btn").onclick = async () => {
  const b = $("#gen-btn");
  b.disabled = true; b.textContent = "بيكتب...";
  try {
    const r = await api("/api/script", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        idea: $("#gen-idea").value, url: $("#gen-url").value,
        seconds: parseInt($("#gen-seconds").value, 10), language: $("#gen-lang").value,
      }),
    });
    $("#new-script").value = r.script;
    if (!$("#new-title").value.trim()) $("#new-title").value = $("#gen-idea").value.trim().slice(0, 40);
    $("#gen-note").textContent = r.ai ? "اتكتب بـ Gemini، راجعه وعدّل." :
      "مفيش مفتاح Gemini شغال فده هيكل بسيط، عدّله بنفسك أو ضيف المفتاح في الإعدادات.";
  } catch (e) { toast(e.message); }
  b.disabled = false; b.textContent = "اكتب السكريبت";
};

let TEMPLATES = [];
async function loadStyles() {
  TEMPLATES = await api("/api/templates");
  const presets = await api("/api/presets");
  const nt = $("#new-template"), np = $("#new-preset"), ss = $("#style-select");
  nt.innerHTML = `<option value="">الإعدادات العامة</option>` +
    TEMPLATES.map((t) => `<option value="${t.id}">${t.label} (${t.info})</option>`).join("");
  np.innerHTML = `<option value="">بدون</option>`;
  ss.innerHTML = `<option value="">ستايل: الإعدادات العامة</option>` +
    TEMPLATES.map((t) => `<option value="t:${t.id}">قالب: ${t.label}</option>`).join("") +
    presets.map((n) => `<option value="p:${n}">محفوظ: ${n}</option>`).join("");
  presets.forEach((n) => {
    const o = document.createElement("option");
    o.value = n; o.textContent = n;
    np.appendChild(o);
  });
}

$("#style-select").onchange = async (e) => {
  if (!currentProject) return;
  const v = e.target.value;
  const body = v.startsWith("t:") ? { template: v.slice(2) } : v.startsWith("p:") ? { preset: v.slice(2) } : {};
  try {
    await api(`/api/projects/${currentProject.id}/style`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    toast("اتطبق الستايل، شغّل تاني عشان يتطبق");
    openProject(currentProject.id);
  } catch (err) { toast(err.message); }
};

$("#save-style-btn").onclick = async () => {
  const name = prompt("اسم الستايل المحفوظ");
  if (!name || !name.trim()) return;
  try {
    await api("/api/presets", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ name, project_id: currentProject ? currentProject.id : "" }),
    });
    await loadStyles();
    toast("اتحفظ الستايل");
  } catch (err) { toast(err.message); }
};

$("#create-btn").onclick = async () => {
  const title = $("#new-title").value.trim() || "مشروع بدون اسم";
  const script = $("#new-script").value.trim();
  if (!script) { toast("اكتب السكريبت الأول"); return; }
  const p = await api("/api/projects", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ title, script, template: $("#new-template").value, preset: $("#new-preset").value }),
  });
  $("#new-title").value = ""; $("#new-script").value = "";
  openProject(p.id);
};

$("#batch-btn").onclick = async () => {
  const parts = $("#batch-script").value.split(/^\s*---\s*$/m)
    .map((t) => t.trim()).filter(Boolean);
  if (!parts.length) { toast("اكتب سكريبت واحد على الأقل"); return; }
  const r = await api("/api/batch", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ items: parts.map((script) => ({ title: "", script })) }),
  });
  $("#batch-script").value = "";
  toast(`اتضاف ${r.queued.length} للطابور`);
  loadProjects();
  show("projects");
};

$("#cancel-btn").onclick = async () => {
  if (!currentProject) return;
  try {
    await api(`/api/projects/${currentProject.id}/cancel`, { method: "POST" });
    toast("هيقف بعد الخطوة الحالية");
  } catch (e) { toast(e.message); }
};

$("#rename-btn").onclick = async () => {
  if (!currentProject) return;
  const title = prompt("الاسم الجديد", currentProject.title);
  if (!title || !title.trim()) return;
  try {
    await api(`/api/projects/${currentProject.id}/rename`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title }),
    });
    openProject(currentProject.id);
  } catch (e) { toast(e.message); }
};

$("#delete-btn").onclick = async () => {
  if (!currentProject || !confirm("تحذف المشروع وكل ملفاته؟")) return;
  try {
    await api(`/api/projects/${currentProject.id}`, { method: "DELETE" });
    currentProject = null;
    await loadProjects();
    show("projects");
  } catch (e) { toast(e.message); }
};

$("#add-scene-btn").onclick = async () => {
  if (!currentProject) return;
  const text = prompt("نص المشهد الجديد (هيتحط في الآخر)");
  if (!text || !text.trim()) return;
  try {
    await api(`/api/projects/${currentProject.id}/scenes`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text, after: 9999 }),
    });
    openProject(currentProject.id);
  } catch (e) { toast(e.message); }
};

// Quick low-res silent preview in a floating player.
async function showPreview(btn, path) {
  const old = btn.innerHTML; // innerHTML: the button carries an icon
  btn.disabled = true; btn.textContent = "بيجهّز...";
  try {
    const r = await api(path, { method: "POST" });
    let v = document.getElementById("preview-video");
    if (!v) {
      v = document.createElement("video");
      v.id = "preview-video"; v.controls = true;
      v.style.cssText = "position:fixed;bottom:12px;left:12px;max-height:50vh;max-width:90vw;z-index:50;background:#000;border-radius:12px;box-shadow:0 18px 48px rgba(0,0,0,.45)";
      document.body.appendChild(v);
    }
    v.src = r.url + "?t=" + Date.now();
    v.play().catch(() => {});
  } catch (e) { toast(e.message); }
  btn.disabled = false; btn.innerHTML = old;
}
$("#preview-btn").onclick = (ev) => { if (currentProject) showPreview(ev.currentTarget, `/api/projects/${currentProject.id}/preview`); };

async function loadPublishInfo() {
  try {
    const s = await api("/api/publish/status");
    const f = (n, v) => `${n}: ${v.connected ? "متصل ✓" : v.configured ? "جاهز للربط" : "مش مضبوط"}`;
    $("#publish-info").textContent = `${f("YouTube", s.youtube)} | ${f("TikTok", s.tiktok)} | Instagram: ${s.instagram.connected ? "جاهز ✓" : "مش مضبوط"}` +
      ` | Redirect URI لـ YouTube: ${s.youtube.redirect_uri} | لـ TikTok: ${s.tiktok.redirect_uri}`;
  } catch (e) { /* settings page still works without it */ }
}
async function publish(btn, provider) {
  if (!currentProject) return;
  if (currentProject.status !== "done") { toast("اعمل الفيديو الأول"); return; }
  const old = btn.innerHTML;
  btn.disabled = true; btn.textContent = "بيرفع...";
  try {
    const r = await api(`/api/projects/${currentProject.id}/publish/${provider}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ title: currentProject.title, privacy: "private" }),
    });
    toast(r.url ? "اترفع (خاص): " + r.url : r.note);
    openProject(currentProject.id);
  } catch (e) { toast(e.message); }
  btn.disabled = false; btn.innerHTML = old;
}
$("#yt-pub-btn").onclick = (ev) => publish(ev.currentTarget, "youtube");
$("#tt-pub-btn").onclick = (ev) => publish(ev.currentTarget, "tiktok");
$("#ig-pub-btn").onclick = (ev) => publish(ev.currentTarget, "instagram");
loadPublishInfo();

$("#run-btn").onclick = async () => {
  if (!currentProject) return;
  await api(`/api/projects/${currentProject.id}/run`, { method: "POST" });
  openProject(currentProject.id);
};

async function loadFonts() {
  const info = await api("/api/fonts");
  document.querySelectorAll(".cap-font").forEach((sel) => {
    const keep = sel.value;
    sel.innerHTML = `<option value="">تلقائي (حسب لغة السكريبت)</option>` +
      info.fonts.map((f) => `<option value="${f.family}" data-file="${f.file}">${f.family}</option>`).join("");
    sel.value = keep;
  });
  document.dispatchEvent(new Event("fonts-loaded"));
  $("#caption-note").textContent = info.styled_captions ? "" :
    "الـ ffmpeg عندك مفيهوش libass، فهيستخدم الكابشن الكلاسيك.";
  const rec = $("#font-recommended");
  rec.innerHTML = "";
  info.recommended.forEach((r) => {
    const b = document.createElement("button");
    b.className = "btn small secondary";
    b.textContent = (r.installed ? "✓ " : "تنزيل ") + r.label;
    b.disabled = r.installed;
    b.onclick = async () => {
      b.disabled = true; b.textContent = "بيتنزل...";
      try {
        await api("/api/fonts/install", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ id: r.id }),
        });
        await loadFonts();
        toast("اتنزل الخط");
      } catch (e) { toast(e.message); loadFonts(); }
    };
    rec.appendChild(b);
  });
}

$("#font-upload").onclick = async () => {
  const f = $("#font-file").files[0];
  if (!f) { toast("اختار ملف خط الأول"); return; }
  try {
    await api("/api/fonts?name=" + encodeURIComponent(f.name), { method: "POST", body: f });
    await loadFonts();
    toast("اترفع الخط");
  } catch (e) { toast(e.message); }
};

$("#font-delete").onclick = async () => {
  const o = document.querySelector("#cap-group .cap-font").selectedOptions[0];
  if (!o || !o.dataset.file) return;
  await api("/api/fonts/" + encodeURIComponent(o.dataset.file), { method: "DELETE" });
  await loadFonts();
};

async function loadMusic() {
  const sel = $("#music-track");
  const names = await api("/api/music");
  sel.innerHTML = "";
  [["", "بدون موسيقى"], ...names.map((n) => [n, n])].forEach(([v, t]) => {
    const o = document.createElement("option");
    o.value = v; o.textContent = t;
    sel.appendChild(o);
  });
}

$("#music-upload").onclick = async () => {
  const f = $("#music-file").files[0];
  if (!f) { toast("اختار ملف الأول"); return; }
  try {
    const r = await api("/api/music?name=" + encodeURIComponent(f.name), { method: "POST", body: f });
    await loadMusic();
    $("#music-track").value = r.name;
    toast("اترفع، دوس حفظ الإعدادات");
  } catch (e) { toast(e.message); }
};

$("#music-delete").onclick = async () => {
  const n = $("#music-track").value;
  if (!n) return;
  await api("/api/music/" + encodeURIComponent(n), { method: "DELETE" });
  await loadMusic();
};

// The switch captions end with (شغال) or (مقفول); keep them true to the switch.
// A <label> next to an input is not a label for it until it is associated, and
// a screen reader then announces 50 nameless fields on the settings page.
function linkFieldLabels(root) {
  (root || document).querySelectorAll(".field").forEach((f) => {
    const lab = f.querySelector(":scope > label");
    const ctl = f.querySelector("input:not([type=hidden]), select, textarea");
    if (!lab || !ctl) return;
    if (!ctl.id) ctl.id = "fld-" + Math.random().toString(36).slice(2, 9);
    if (!lab.htmlFor) lab.htmlFor = ctl.id;
    if (!ctl.getAttribute("aria-label") && !(ctl.labels && ctl.labels.length)) {
      ctl.setAttribute("aria-label", lab.textContent.trim());
    }
  });
}

// The switch checkboxes sit inside a <label> that holds only the slider, so a
// screen reader has no name for them; take it from the row's own text.
function labelSwitches(root) {
  (root || document).querySelectorAll(".switchrow").forEach((row) => {
    const cb = row.querySelector('input[type="checkbox"]');
    if (!cb || cb.getAttribute("aria-label")) return;
    const text = (row.querySelector("strong, div") || {}).textContent || "";
    const name = text.replace(/\((شغال|مقفول)\)/, "").trim().slice(0, 80);
    if (name) cb.setAttribute("aria-label", name);
  });
}

function syncSwitchLabels() {
  document.querySelectorAll(".switchrow").forEach((row) => {
    const cb = row.querySelector("input[type=checkbox]");
    if (!cb) return;
    const label = [...row.querySelectorAll("strong, .muted, .desc")]
      .find((el) => /\((شغال|مقفول)\)/.test(el.textContent));
    if (!label) return;
    label.textContent = label.textContent.replace(/\((شغال|مقفول)\)/, cb.checked ? "(شغال)" : "(مقفول)");
  });
}
document.addEventListener("change", (e) => {
  if (e.target.matches(".switchrow input[type=checkbox]")) syncSwitchLabels();
});

async function loadSettings() {
  await loadMusic();
  await loadFonts();
  const s = await api("/api/settings");
  document.querySelectorAll("[data-set]").forEach((el) => {
    const k = el.dataset.set;
    if (el.type === "checkbox") el.checked = !!s[k];
    else el.value = s[k] ?? "";
  });
  syncSwitchLabels();
  linkFieldLabels();
  labelSwitches();
  loadHW(false);
}

// hardware-encoder test result (tested on this device, not guaranteed elsewhere)
async function loadHW(retest) {
  const box = $("#hw-info");
  if (!box) return;
  box.textContent = "...";
  const v = await api("/api/encoders" + (retest ? "/test" : ""), retest ? { method: "POST" } : undefined);
  let line;
  if (!v.tested) line = "لسه متجربش. دوس اختبر جهازي.";
  else if (v.working && !v.failed) line = "اشتغل على جهازك: " + v.working;
  else if (v.failed) line = "فشل وقت المونتاج فرجع للتشفير العادي.";
  else if (v.listed.length) line = "موجود في ffmpeg (" + v.listed.join(", ") + ") بس التجربة فشلت على جهازك.";
  else line = "مفيش تشفير هاردوير في ffmpeg بتاعك، هيشتغل بالتشفير العادي.";
  box.textContent = line + " — " + v.note;
}
$("#hw-test").onclick = () => loadHW(true);

$("#save-settings").onclick = async () => {
  const s = await api("/api/settings");
  document.querySelectorAll("[data-set]").forEach((el) => {
    const k = el.dataset.set;
    if (el.type === "checkbox") s[k] = el.checked;
    else if (el.type === "number" || el.type === "range") s[k] = parseFloat(el.value) || 0;
    else s[k] = el.value;
  });
  await api("/api/settings", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(s),
  });
  toast("اتحفظت الإعدادات");
};

$("#new-project-btn").onclick = () => { loadStyles(); show("new"); };

// A hash change (back button, bookmark, a hand-edited URL) must open the view
// it names; before this the address bar changed and nothing else did.
window.addEventListener("hashchange", async () => {
  const h = location.hash.replace("#", "");
  if (h === "project") return; // bare view name, no id: nothing to open
  if (h === "settings") { await loadSettings(); show("settings"); }
  else if (h === "new") { loadStyles(); show("new"); }
  else if (h.startsWith("project=")) openProject(h.slice(8));
  else if (h === "" || h === "projects") { await loadProjects(); show("projects"); }
});

// initial route
linkFieldLabels();
labelSwitches();
(async () => {
  try { await loadStyles(); } catch (e) { /* styles are optional */ }
  const h = location.hash.replace("#", "");
  if (h === "settings") { await loadSettings(); show("settings"); }
  else if (h === "new") show("new");
  else if (h.startsWith("project=")) openProject(h.slice(8));
  else { await loadProjects(); show("projects"); }
})();
