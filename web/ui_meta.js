// Post-ready pack per video: title, description, hashtags and a thumbnail
const pv4 = document.querySelector("#view-project");
const mb = document.createElement("div");
mb.className = "settings-group";
mb.innerHTML = `<h2>جاهز للنشر</h2><div id="meta-body" class="muted">بيظهر بعد ما الفيديو يخلص (لو الميزة شغالة في الإعدادات).</div>`;
pv4.appendChild(mb);
const metaBody = mb.querySelector("#meta-body");
const metaEsc = (t) => String(t ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));

function renderMeta(m) {
  if (!m.ready) { metaBody.textContent = "بيظهر بعد ما الفيديو يخلص (لو الميزة شغالة في الإعدادات)."; return; }
  const tags = (m.tags || []).map((t) => "#" + t).join(" ");
  metaBody.innerHTML = `${m.thumb_url ? `<img src="${metaEsc(m.thumb_url)}" alt="" style="max-width:160px;border-radius:8px;float:inline-start;margin-inline-end:12px">` : ""}
    <div><strong>العنوان</strong>: <span id="m-title"></span> <button class="ghost small" data-c="m-title" type="button">نسخ</button></div>
    <div style="margin-top:6px"><strong>الوصف</strong>: <span id="m-desc"></span> <button class="ghost small" data-c="m-desc" type="button">نسخ</button></div>
    <div style="margin-top:6px"><strong>الهاشتاجات</strong>: <span id="m-tags" dir="auto"></span> <button class="ghost small" data-c="m-tags" type="button">نسخ</button></div>
    <div class="muted" style="margin-top:6px">${m.ai ? "كتبها Gemini" : "من نص السكريبت (من غير Gemini)"}</div>`;
  metaBody.querySelector("#m-title").textContent = m.title;
  metaBody.querySelector("#m-desc").textContent = m.description;
  metaBody.querySelector("#m-tags").textContent = tags;
  metaBody.querySelectorAll("[data-c]").forEach((b) => {
    b.onclick = () => navigator.clipboard?.writeText(metaBody.querySelector("#" + b.dataset.c).textContent).then(() => toast("اتنسخ"));
  });
}

let metaLastId = null, metaLastDone = false;
async function loadMeta() {
  if (!currentProject) return;
  try { renderMeta(await api(`/api/projects/${currentProject.id}/meta`)); } catch (e) { /* not there yet */ }
}
setInterval(() => {
  if (!currentProject || pv4.classList.contains("hidden")) return;
  if (currentProject.id !== metaLastId) { metaLastId = currentProject.id; metaLastDone = false; loadMeta(); }
  else if (currentProject.status === "done" && !metaLastDone) { metaLastDone = true; loadMeta(); }
}, 1500);
