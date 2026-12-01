// Mood music: per-project switch, per-scene mood, and tagging library tracks.
const MOOD_AR = { calm: "هادي", upbeat: "حماسي", dramatic: "درامي", sad: "حزين", mysterious: "غامض" };
const pv = document.querySelector("#view-project");
const box = document.createElement("div");
box.className = "settings-group";
box.innerHTML = `<h2>موسيقى حسب المزاج</h2>
  <p class="muted">كل مشهد له مزاج، والموسيقى بتتغير معاه. لازم تحدد مزاج لكل مقطوعة في الإعدادات.</p>
  <label><input type="checkbox" id="mood-on"> شغّل موسيقى المزاج للمشروع ده</label>
  <div id="mood-scenes" class="row" style="margin-top:8px"></div>`;
pv.appendChild(box);
let lastId = null;
async function loadProjectMoods() {
  if (!currentProject) return;
  const r = await api(`/api/projects/${currentProject.id}/moods`);
  box.querySelector("#mood-on").checked = r.enabled;
  const locked = working(currentProject.status);
  box.querySelector("#mood-on").disabled = locked;
  const wrap = box.querySelector("#mood-scenes");
  wrap.innerHTML = "";
  r.scenes.forEach((m, i) => {
    const l = document.createElement("label");
    l.style.marginInlineEnd = "10px";
    l.innerHTML = `مشهد ${i + 1} <select>${r.moods.map((x) => `<option value="${x}"${x === m ? " selected" : ""}>${MOOD_AR[x] || x}</option>`).join("")}</select>`;
    const sel = l.querySelector("select");
    sel.disabled = locked;
    sel.onchange = () => api(`/api/projects/${currentProject.id}/moods`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ scene: i, mood: sel.value }),
    }).catch((e) => toast(e.message));
    wrap.appendChild(l);
  });
}
box.querySelector("#mood-on").onchange = (ev) => api(`/api/projects/${currentProject.id}/moods`, {
  method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ enabled: ev.target.checked }),
}).catch((e) => { toast(e.message); ev.target.checked = !ev.target.checked; });
setInterval(() => {
  if (currentProject && !pv.classList.contains("hidden") && currentProject.id !== lastId) {
    lastId = currentProject.id; loadProjectMoods().catch(() => {});
  }
}, 700);

// library tracks get a mood tag
const sv = document.querySelector("#view-settings");
const tb = document.createElement("div");
tb.className = "settings-group";
tb.innerHTML = `<h2>مزاج مقطوعات الموسيقى</h2><div id="track-moods"></div>`;
sv.insertBefore(tb, sv.querySelector("#save-settings"));
async function loadTrackMoods() {
  const [names, info] = await Promise.all([api("/api/music"), api("/api/music/moods")]);
  const wrap = tb.querySelector("#track-moods");
  wrap.innerHTML = names.length ? "" : `<p class="muted">ارفع مقطوعات الأول من قسم مكتبة الموسيقى.</p>`;
  names.forEach((n) => {
    const row = document.createElement("div");
    row.className = "field";
    row.innerHTML = `<label>${n}</label><select><option value="">بدون</option>${info.moods.map((x) => `<option value="${x}"${info.tracks[n] === x ? " selected" : ""}>${MOOD_AR[x] || x}</option>`).join("")}</select>`;
    row.querySelector("select").onchange = (ev) => api("/api/music/mood", {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ name: n, mood: ev.target.value }),
    }).catch((e) => toast(e.message));
    wrap.appendChild(row);
  });
}
document.querySelector('nav button[data-view="settings"]').addEventListener("click", () => setTimeout(() => loadTrackMoods().catch(() => {}), 300));
loadTrackMoods().catch(() => {}); // hash navigation never clicks the nav button
