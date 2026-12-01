// Voice picker in Settings: list, preview, set default (overall or per language), clone.
const view = document.querySelector("#view-settings");
const box = document.createElement("div");
box.className = "settings-group";
box.innerHTML = `<h2>الأصوات (ElevenLabs)</h2>
  <p class="muted" id="voice-note">ضيف مفتاح ElevenLabs واحفظ الإعدادات الأول، وبعدين اضغط تحميل الأصوات.</p>
  <div class="row"><button class="btn small secondary" id="voice-load">تحميل الأصوات</button></div>
  <div class="field"><label>الصوت</label><select id="voice-sel"></select></div>
  <div class="field"><label>اللغة (فاضي = الافتراضي لكل اللغات)</label><select id="voice-lang"><option value="">كل اللغات</option></select></div>
  <div class="row">
    <button class="btn small secondary" id="voice-prev">سمّع</button>
    <button class="btn small" id="voice-def">اجعله الافتراضي</button>
  </div>
  <audio id="voice-audio" controls class="hidden" style="width:100%;margin-top:8px"></audio>
  <h3>استنساخ صوتك</h3>
  <p class="muted">ارفع تسجيل واضح لصوتك (دقيقة أو أكتر، من غير موسيقى). بيتحول لصوت جديد على حسابك.</p>
  <div class="field"><input type="text" id="clone-name" placeholder="اسم الصوت"></div>
  <div class="row"><input type="file" id="clone-file" accept="audio/*"><button class="btn small secondary" id="clone-go">استنسخ</button></div>`;
view.insertBefore(box, view.querySelector("#save-settings"));
const q = (s) => box.querySelector(s);
async function loadVoices() {
  const r = await api("/api/voices");
  if (!r.configured) { toast("ضيف مفتاح ElevenLabs في الإعدادات الأول"); return; }
  q("#voice-sel").innerHTML = r.voices.map((v) => `<option value="${v.id}">${v.name} (${v.category})</option>`).join("");
  q("#voice-note").textContent = `${r.voices.length} صوت على حسابك.`;
  const langs = await api("/api/languages");
  q("#voice-lang").innerHTML = `<option value="">كل اللغات</option>` + langs.map((l) => `<option value="${l.code}">${l.label}</option>`).join("");
}
q("#voice-load").onclick = () => loadVoices().catch((e) => toast(e.message));
q("#voice-prev").onclick = async () => {
  const id = q("#voice-sel").value;
  if (!id) { toast("اختار صوت"); return; }
  try {
    const r = await api("/api/voices/preview", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ voice_id: id }) });
    const a = q("#voice-audio"); a.classList.remove("hidden"); a.src = r.url + "?t=" + Date.now(); a.play().catch(() => {});
  } catch (e) { toast(e.message); }
};
q("#voice-def").onclick = async () => {
  const id = q("#voice-sel").value;
  if (!id) { toast("اختار صوت"); return; }
  try {
    await api("/api/voices/default", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ voice_id: id, lang: q("#voice-lang").value }) });
    toast("اتحفظ الصوت");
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
