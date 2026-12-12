// Voice and engine picker in Settings: model (best first), voices with gender,
// preview and a paid tag, default voice (overall or per language), clone.
const view = document.querySelector("#view-settings");
const box = document.createElement("div");
box.className = "settings-group";
box.innerHTML = `<h2>الصوت (ElevenLabs)</h2>
  <p class="muted" id="voice-note">ضيف مفتاح ElevenLabs واحفظ الإعدادات الأول، وبعدين اضغط تحميل الأصوات.</p>
  <div class="row"><button class="btn small secondary" id="voice-load">تحميل الأصوات والموديلات</button></div>
  <div class="field"><label>الموديل (من الأعلى جودة للأقل)</label><select id="model-sel"><option value="">تلقائي: الأفضل المتاح على مفتاحك</option></select>
    <p class="muted" id="model-note"></p></div>
  <div class="field"><label>النوع</label><select id="voice-gender"><option value="">الكل</option><option value="male">مذكر</option><option value="female">مؤنث</option></select></div>
  <div class="field"><label>اللهجة / اللكنة</label><select id="voice-accent"><option value="">الكل</option></select></div>
  <div class="field"><label>الصوت</label><select id="voice-sel"></select><p class="muted" id="voice-desc"></p></div>
  <div class="field"><label>اللغة (فاضي = الافتراضي لكل اللغات)</label><select id="voice-lang"><option value="">كل اللغات</option></select></div>
  <div class="field"><label>جملة التجربة</label><input type="text" id="voice-text" value="هل تعلم أن للأخطبوط ثلاثة قلوب؟"></div>
  <div class="row">
    <button class="btn small secondary" id="voice-sample">عينة الصوت (مجانية)</button>
    <button class="btn small secondary" id="voice-prev">جرّب بالموديل المختار</button>
    <button class="btn small" id="voice-def">اجعله الافتراضي</button>
  </div>
  <p class="muted">"جرّب بالموديل" بيصرف حروف من رصيدك على ElevenLabs. العينة المجانية بتسمعك الصوت بس بموديل ElevenLabs القديم.</p>
  <audio id="voice-audio" controls class="hidden" style="width:100%;margin-top:8px"></audio>
  <h3>استنساخ صوتك</h3>
  <p class="muted">ارفع تسجيل واضح لصوتك (دقيقة أو أكتر، من غير موسيقى). الاستنساخ محتاج باقة مدفوعة.</p>
  <div class="field"><input type="text" id="clone-name" placeholder="اسم الصوت"></div>
  <div class="row"><input type="file" id="clone-file" accept="audio/*" aria-label="ملف صوتي لاستنساخ الصوت"><button class="btn small secondary" id="clone-go">استنسخ</button></div>
  <datalist id="voice-list"></datalist>`;
view.insertBefore(box, view.querySelector("#save-settings"));
const q = (s) => box.querySelector(s);
const esc = (t) => String(t ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
const GENDER = { male: "مذكر", female: "مؤنث", neutral: "محايد", unknown: "غير محدد" };
let voices = [], plan = "";

function renderVoices() {
  const g = q("#voice-gender").value;
  const ac = q("#voice-accent").value;
  const list = voices.filter((v) => (!g || v.gender === g) && (!ac || (v.accent || "") === ac));
  q("#voice-sel").innerHTML = list.map((v) =>
    `<option value="${esc(v.id)}">${esc(v.name)} · ${GENDER[v.gender] || ""}${v.accent ? " · " + esc(v.accent) : ""}${v.paid ? " · 💎 باقة مدفوعة" : ""}</option>`).join("");
  q("#voice-note").textContent = `${list.length} من ${voices.length} صوت على حسابك (الباقة: ${plan || "؟"}).` +
    (voices.some((v) => v.paid) ? " الأصوات اللي عليها 💎 محتاجة باقة مدفوعة عشان تشتغل من البرنامج." : "");
  showDesc();
}
function showDesc() {
  const v = voices.find((x) => x.id === q("#voice-sel").value);
  q("#voice-desc").textContent = v ? [v.description, v.accent, v.paid ? "💎 محتاج باقة مدفوعة" : ""].filter(Boolean).join(" · ") : "";
}
async function loadVoices() {
  const r = await api("/api/voices");
  if (!r.configured) { toast("ضيف مفتاح ElevenLabs في الإعدادات الأول"); return; }
  voices = r.voices; plan = r.plan;
  q("#voice-list").innerHTML = voices.map((v) => `<option value="${esc(v.id)}">${esc(v.name)}${v.paid ? " (مدفوع)" : ""}</option>`).join("");
  document.querySelectorAll("datalist#voice-list").forEach((d) => { if (d !== q("#voice-list")) d.remove(); });
  document.body.appendChild(q("#voice-list"));
  const accents = [...new Set(voices.map((v) => v.accent).filter(Boolean))].sort();
  const keep = q("#voice-accent").value;
  q("#voice-accent").innerHTML = `<option value="">الكل</option>` + accents.map((a) => `<option value="${esc(a)}">${esc(a)}</option>`).join("");
  q("#voice-accent").value = accents.includes(keep) ? keep : "";
  renderVoices();
  const langs = await api("/api/languages");
  q("#voice-lang").innerHTML = `<option value="">كل اللغات</option>` + langs.map((l) => `<option value="${l.code}">${l.label}</option>`).join("");
  const m = await api("/api/voices/models");
  q("#model-sel").innerHTML = `<option value="">تلقائي: الأفضل المتاح (${esc(m.best)})</option>` +
    m.models.map((x, i) => `<option value="${esc(x.id)}">${i + 1}. ${esc(x.name)}${x.cost < 1 ? " · أرخص" : ""}</option>`).join("");
  q("#model-sel").value = m.selected || "";
  q("#model-note").textContent = "الترتيب تقدير مني مش مقياس رسمي من ElevenLabs.";
}
q("#voice-load").onclick = () => loadVoices().catch((e) => toast(e.message));
q("#voice-gender").onchange = renderVoices;
q("#voice-accent").onchange = renderVoices;
q("#voice-sel").onchange = showDesc;
q("#model-sel").onchange = async () => {
  try {
    await api("/api/voices/model", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ model: q("#model-sel").value }) });
    toast("اتحفظ الموديل");
  } catch (e) { toast(e.message); }
};
function play(url) { const a = q("#voice-audio"); a.classList.remove("hidden"); a.src = url; a.play().catch(() => {}); }
q("#voice-sample").onclick = () => {
  const v = voices.find((x) => x.id === q("#voice-sel").value);
  if (!v || !v.preview_url) { toast("مفيش عينة للصوت ده"); return; }
  play(v.preview_url);
};
q("#voice-prev").onclick = async () => {
  const id = q("#voice-sel").value;
  if (!id) { toast("اختار صوت"); return; }
  const b = q("#voice-prev"); b.disabled = true;
  try {
    const r = await api("/api/voices/preview", { method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ voice_id: id, text: q("#voice-text").value, model: q("#model-sel").value }) });
    play(r.url + "?t=" + Date.now());
  } catch (e) { toast(e.message); }
  b.disabled = false;
};
q("#voice-def").onclick = async () => {
  const id = q("#voice-sel").value;
  if (!id) { toast("اختار صوت"); return; }
  const v = voices.find((x) => x.id === id);
  try {
    await api("/api/voices/default", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ voice_id: id, lang: q("#voice-lang").value }) });
    toast(v && v.paid ? "اتحفظ، بس الصوت ده محتاج باقة مدفوعة" : "اتحفظ الصوت");
    if (!q("#voice-lang").value) { const f = document.querySelector('[data-set="elevenlabs_voice_id"]'); if (f) f.value = id; }
  } catch (e) { toast(e.message); }
};
q("#clone-go").onclick = async (ev) => {
  const f = q("#clone-file").files[0], name = q("#clone-name").value.trim();
  if (!f || !name) { toast("اكتب اسم واختار ملف صوت"); return; }
  const b = ev.target; b.disabled = true; b.textContent = "بيرفع...";
  try {
    await api(`/api/voices/clone?name=${encodeURIComponent(name)}&file=${encodeURIComponent(f.name)}`, { method: "POST", body: f });
    toast("اتعمل الصوت الجديد");
    await loadVoices();
  } catch (e) { toast(e.message); }
  b.disabled = false; b.textContent = "استنسخ";
};
