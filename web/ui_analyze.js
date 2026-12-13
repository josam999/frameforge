// Script analysis: opening strength, hook suggestion and scene split, with apply.
const pv = document.querySelector("#view-project");
const box = document.createElement("div");
box.className = "settings-group";
box.innerHTML = `<h2>تحليل السكريبت</h2>
  <p class="muted">بيقيّم أول 3 ثواني (الهوك) ويقترح تقسيم أقوى للمشاهد.</p>
  <button class="btn small secondary" id="an-go">حلّل السكريبت</button>
  <div id="an-out" class="hidden">
    <p id="an-score"></p><ul id="an-notes"></ul>
    <label>المشاهد المقترحة (كل سطر مشهد، السطر الأول هو الهوك)</label>
    <textarea id="an-scenes" rows="8" style="width:100%"></textarea>
    <button class="btn small" id="an-apply">طبّق التقسيم</button>
  </div>`;
pv.appendChild(box);
const q = (s) => box.querySelector(s);
q("#an-go").onclick = async (ev) => {
  if (!currentProject) return;
  ev.currentTarget.disabled = true;
  try {
    const a = await api(`/api/projects/${currentProject.id}/analyze`, { method: "POST" });
    q("#an-out").classList.remove("hidden");
    q("#an-score").textContent = `قوة البداية: ${a.score}/100${a.ai ? " (Gemini)" : ""} | الهوك المقترح: ${a.hook}`;
    q("#an-notes").innerHTML = (a.notes || []).map((n) => `<li>${n.replace(/</g, "&lt;")}</li>`).join("");
    q("#an-scenes").value = (a.scenes || []).join("\n");
  } catch (e) { toast(e.message); }
  ev.currentTarget.disabled = false;
};
q("#an-apply").onclick = async () => {
  if (!currentProject) return;
  if (working(currentProject.status)) { toast("استنى المشروع يخلص"); return; }
  if (!confirm("هيتبدل تقسيم المشاهد الحالي. تكمل؟")) return;
  try {
    const scenes = q("#an-scenes").value.split("\n");
    await api(`/api/projects/${currentProject.id}/analyze/apply`, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ scenes }),
    });
    toast("اتطبق التقسيم");
    openProject(currentProject.id);
  } catch (e) { toast(e.message); }
};
