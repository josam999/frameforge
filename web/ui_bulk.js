// Topics list to finished videos. Only shown when the switch is on in Settings.
const nv = document.querySelector("#view-new");
const bp = document.createElement("div");
bp.className = "panel hidden";
bp.innerHTML = `<h2 style="margin-bottom:4px">أفكار لفيديوهات</h2>
  <p class="muted" style="margin-bottom:14px">فكرة في كل سطر (لحد 30). البرنامج يكتب سكريبت لكل فكرة بـ Gemini وبيحط الفيديوهات في الطابور ورا بعض. بينتظر كام ثانية بين كل فكرة عشان حدود Gemini المجانية.</p>
  <div class="field"><textarea id="bulk-topics" placeholder="لماذا السماء زرقاء؟&#10;ثلاث حقائق عن الأخطبوط"></textarea></div>
  <div class="row"><button class="btn secondary" id="bulk-go" type="button">ابدأ</button><button class="btn secondary" id="bulk-stop" type="button">وقّف</button></div>
  <div class="muted" id="bulk-status" style="margin-top:8px"></div>`;
nv.appendChild(bp);
const bq = (s) => bp.querySelector(s);
let bulkTimer = null;

async function bulkRefresh() {
  const s = await api("/api/bulk/status");
  if (!s.total) { bq("#bulk-status").textContent = ""; return s; }
  bq("#bulk-status").textContent = `${s.done} من ${s.total} اتكتب سكريبتها · في الطابور: ${s.queued.length} · فشل: ${s.failed.length}${s.running ? " · شغال..." : ""}`;
  return s;
}
async function bulkWatch() {
  clearInterval(bulkTimer);
  bulkTimer = setInterval(async () => {
    try { const s = await bulkRefresh(); if (!s.running) clearInterval(bulkTimer); } catch (e) { clearInterval(bulkTimer); }
  }, 3000);
}
async function bulkShowIfOn() {
  try {
    const s = await api("/api/settings");
    bp.classList.toggle("hidden", !s.bulk_topics);
    if (s.bulk_topics) { const st = await bulkRefresh(); if (st.running) bulkWatch(); }
  } catch (e) { bp.classList.add("hidden"); }
}
// both entry points to the new-project page: the nav tab and the button
["#new-project-btn", 'nav button[data-view="new"]'].forEach((sel) => {
  const b = document.querySelector(sel);
  if (b) b.addEventListener("click", bulkShowIfOn);
});
bq("#bulk-go").onclick = async () => {
  const topics = bq("#bulk-topics").value.split("\n").map((t) => t.trim()).filter(Boolean);
  if (!topics.length) { toast("اكتب فكرة واحدة على الأقل"); return; }
  try {
    await api("/api/bulk/topics", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ topics }) });
    toast("بدأت");
    bulkWatch();
  } catch (e) { toast(e.message); }
};
bq("#bulk-stop").onclick = async () => { await api("/api/bulk/stop", { method: "POST" }); toast("هيوقف بعد الفكرة الحالية"); };
