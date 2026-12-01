// Watch folder: drop a script file and it becomes a queued project
const sv3 = document.querySelector("#view-settings");
const wb = document.createElement("div");
wb.className = "settings-group";
wb.innerHTML = `<h2>مجلد المراقبة</h2>
  <p class="muted">حدد مجلد على السيرفر. أي ملف سكريبت (.txt أو .md) يتنزل فيه بيتحول لمشروع ويتحط في الطابور لوحده.</p>
  <div class="field"><label>مسار المجلد</label><input type="text" id="watch-dir" dir="ltr" placeholder="/home/user/frameforge/scripts"></div>
  <label><input type="checkbox" id="watch-on"> فعّل المراقبة</label>
  <button id="watch-scan" class="ghost" type="button" style="margin-top:8px">فحص دلوقتي</button>
  <div id="watch-lists" class="muted" style="margin-top:10px"></div>`;
sv3.insertBefore(wb, sv3.querySelector("#save-settings"));

function watchLists(v) {
  const one = (label, items, cls) => {
    if (!items.length) return "";
    return `<div style="margin-top:6px"><strong>${label}</strong>: ${items.slice(-5).join(", ")}</div>`;
  };
  wb.querySelector("#watch-lists").innerHTML =
    one("مستني", v.pending || []) + one("اتعمله", v.done || []) + one("فشل", v.failed || []);
}

async function loadWatch() {
  const v = await api("/api/watch");
  wb.querySelector("#watch-dir").value = v.dir || "";
  wb.querySelector("#watch-on").checked = !!v.enabled;
  watchLists(v);
}

async function saveWatch() {
  const v = await api("/api/watch/config", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ dir: wb.querySelector("#watch-dir").value, enabled: wb.querySelector("#watch-on").checked }),
  });
  wb.querySelector("#watch-dir").value = v.dir || "";
  wb.querySelector("#watch-on").checked = !!v.enabled;
  watchLists(v);
}

wb.querySelector("#watch-dir").onchange = () => saveWatch().catch((e) => toast(e.message));
wb.querySelector("#watch-on").onchange = () => saveWatch().catch((e) => toast(e.message));
wb.querySelector("#watch-scan").onclick = () => {
  api("/api/watch/scan", { method: "POST" })
    .then((r) => {
      toast(r.queued && r.queued.length ? `اتضاف ${r.queued.length} مشروع` : "مفيش ملفات جديدة");
      watchLists(r.watch);
    })
    .catch((e) => toast(e.message));
};

loadWatch().catch(() => {});
