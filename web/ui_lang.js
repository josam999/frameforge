// Multi-language: make translated copies of the open project.
const head = document.querySelector("#view-project");
const box = document.createElement("div");
box.className = "settings-group";
box.id = "lang-box";
box.innerHTML = `<h2>لغات إضافية</h2>
  <p class="muted">اعمل نسخة مترجمة من الفيديو بصوت وكابشن بلغة تانية.</p>
  <div id="lang-list" class="row"></div>
  <button class="btn small secondary" id="lang-go">اعمل النسخ وشغّلها</button>`;
head.appendChild(box);
let loaded = false;
async function loadLangs() {
  if (loaded) return;
  loaded = true;
  const langs = await api("/api/languages");
  document.querySelector("#lang-list").innerHTML = langs.map((l) =>
    `<label style="margin-inline-end:10px"><input type="checkbox" value="${l.code}"> ${l.label}</label>`).join("");
}
document.querySelector("#lang-go").onclick = async (ev) => {
  if (!currentProject) return;
  const picked = [...document.querySelectorAll("#lang-list input:checked")].map((i) => i.value);
  if (!picked.length) { toast("اختار لغة واحدة على الأقل"); return; }
  const b = ev.target; b.disabled = true;
  try {
    const r = await api(`/api/projects/${currentProject.id}/translate`, {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ langs: picked, run: true }),
    });
    toast(`اتعمل ${r.ids.length} نسخة وبتتشغل في الطابور`);
  } catch (e) { toast(e.message); }
  b.disabled = false;
};
new MutationObserver(loadLangs).observe(head, { attributes: true, attributeFilter: ["class"] });
loadLangs().catch(() => { loaded = false; });
