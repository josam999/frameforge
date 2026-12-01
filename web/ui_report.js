// Per-video report: duration, what services were used and a rough cost
const pv3 = document.querySelector("#view-project");
const rb = document.createElement("div");
rb.className = "settings-group";
rb.innerHTML = `<h2>تقرير الفيديو</h2>
  <div id="report-body" class="muted">شغّل المشروع الأول عشان يظهر التقرير.</div>`;
pv3.appendChild(rb);

function fmtDur(s) {
  if (!s) return "-";
  const m = Math.floor(s / 60), x = Math.round(s % 60);
  return `${m}:${String(x).padStart(2, "0")}`;
}

function renderReport(r) {
  const u = r.usage || {};
  const used = u.gemini_calls || u.elevenlabs_chars || u.local_tts_scenes || u.stock_clips || u.stock_photos || u.generated_cards;
  if (!used && !u.duration_secs) {
    rb.querySelector("#report-body").innerHTML = "شغّل المشروع الأول عشان يظهر التقرير.";
    return;
  }
  const rows = (r.lines || []).map((l) => `<tr><td>${l.service}</td><td>${l.detail}</td><td dir="ltr">${l.cost ? "$" + l.cost.toFixed(3) : "مجاني"}</td></tr>`).join("");
  const feats = [
    u.branded ? "لوجو/انترو" : null,
    u.mood_music ? "موسيقى مزاج" : null,
    u.generated_cards ? `${u.generated_cards} بطاقة ملونة` : null,
  ].filter(Boolean).join("، ");
  rb.querySelector("#report-body").innerHTML = `
    <div>المدة: <strong>${fmtDur(u.duration_secs)}</strong>${feats ? " · " + feats : ""}</div>
    ${rows ? `<table style="width:100%;margin-top:8px;border-collapse:collapse"><tbody>${rows}</tbody></table>
    <div style="margin-top:6px">الإجمالي التقريبي: <strong dir="ltr">$${(r.total || 0).toFixed(3)}</strong></div>` : ""}
    <div class="muted" style="margin-top:6px">${r.note || ""}</div>`;
}

let reportLastId = null, reportLastDone = false;
async function loadReport() {
  if (!currentProject) return;
  try {
    renderReport(await api(`/api/projects/${currentProject.id}/report`));
  } catch (e) { /* project may not exist yet */ }
}
setInterval(() => {
  if (!currentProject || pv3.classList.contains("hidden")) return;
  if (currentProject.id !== reportLastId) {
    reportLastId = currentProject.id;
    reportLastDone = false;
    loadReport();
  } else if (currentProject.status === "done" && !reportLastDone) {
    reportLastDone = true;
    loadReport();
  }
}, 1500);
