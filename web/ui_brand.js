// Branding: a logo watermark plus a fixed intro and outro on every video
const sv2 = document.querySelector("#view-settings");
const bb = document.createElement("div");
bb.className = "settings-group";
bb.innerHTML = `<h2>اللوجو والانترو</h2>
  <p class="muted">اللوجو بيتحط على الفيديو، والانترو والآوتر بيتحطوا في الأول والآخر. الملفات دي بتتطبق على كل الفيديوهات.</p>
  <label><input type="checkbox" id="brand-on"> فعّل اللوجو والانترو</label>
  <div class="field"><label>اللوجو (صورة PNG أو JPG)</label>
    <input type="file" id="brand-logo" accept="image/*" aria-label="ملف اللوجو">
    <div id="brand-logo-prev"></div></div>
  <div class="field"><label>الانترو (فيديو أو صورة)</label>
    <input type="file" id="brand-intro" accept="video/*,image/*" aria-label="ملف الانترو">
    <div id="brand-intro-prev" class="muted"></div></div>
  <div class="field"><label>الآوتر (فيديو أو صورة)</label>
    <input type="file" id="brand-outro" accept="video/*,image/*" aria-label="ملف الآوتر">
    <div id="brand-outro-prev" class="muted"></div></div>
  <div class="field"><label>مكان اللوجو</label>
    <select id="brand-pos">
      <option value="br">تحت يمين</option><option value="bl">تحت شمال</option>
      <option value="tr">فوق يمين</option><option value="tl">فوق شمال</option>
    </select></div>
  <div class="field"><label>حجم اللوجو (% من العرض)</label>
    <input type="number" id="brand-size" min="5" max="40" step="1"></div>
  <div class="field"><label>شفافية اللوجو</label>
    <input type="number" id="brand-op" min="0.2" max="1" step="0.05"></div>
  <div class="field"><label>مدة الصورة لو الانترو/الآوتر صورة (ثانية)</label>
    <input type="number" id="brand-secs" min="0.5" max="10" step="0.5"></div>`;
sv2.insertBefore(bb, sv2.querySelector("#save-settings"));

let brandState = null;

function brandPrev(kind, url) {
  const box = bb.querySelector(`#brand-${kind}-prev`);
  if (!url) {
    box.innerHTML = `<span class="muted">مفيش ملف</span>`;
    return;
  }
  box.innerHTML = "";
  const isImg = /\.(png|jpe?g|webp|gif)$/i.test(url);
  if (isImg) {
    const im = document.createElement("img");
    im.src = url;
    im.style.maxWidth = "160px";
    im.style.maxHeight = "90px";
    im.style.display = "block";
    im.style.marginTop = "6px";
    box.appendChild(im);
  } else {
    const v = document.createElement("video");
    v.src = url;
    v.controls = true;
    v.style.maxWidth = "220px";
    v.style.display = "block";
    v.style.marginTop = "6px";
    box.appendChild(v);
  }
  const del = document.createElement("button");
  del.type = "button";
  del.className = "ghost";
  del.textContent = "امسح";
  del.style.marginTop = "4px";
  del.onclick = () => removeBrand(kind);
  box.appendChild(del);
}

async function loadBrand() {
  const r = await api("/api/brand");
  brandState = r.brand;
  bb.querySelector("#brand-on").checked = r.brand.enabled;
  bb.querySelector("#brand-pos").value = r.brand.position || "br";
  bb.querySelector("#brand-size").value = r.brand.size_pct || 14;
  bb.querySelector("#brand-op").value = r.brand.opacity || 0.85;
  bb.querySelector("#brand-secs").value = r.brand.image_secs || 2.5;
  ["logo", "intro", "outro"].forEach((k) => brandPrev(k, r.files[k]));
}

async function saveBrand(patch) {
  const body = Object.assign({}, brandState, patch);
  brandState = await api("/api/brand/config", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

async function removeBrand(kind) {
  try {
    brandState = await api(`/api/brand/${kind}`, { method: "DELETE" });
    toast("اتمسح");
    loadBrand().catch(() => {});
  } catch (e) {
    toast(e.message);
  }
}

function brandUpload(kind) {
  const input = bb.querySelector(`#brand-${kind}`);
  input.onchange = async () => {
    const f = input.files[0];
    if (!f) return;
    try {
      const r = await fetch(`/api/brand/upload?kind=${kind}&name=${encodeURIComponent(f.name)}`, {
        method: "POST",
        body: f,
      });
      if (!r.ok) throw new Error(await r.text());
      toast("اترفع");
      await loadBrand();
    } catch (e) {
      toast(e.message);
    } finally {
      input.value = "";
    }
  };
}
["logo", "intro", "outro"].forEach(brandUpload);

bb.querySelector("#brand-on").onchange = (ev) =>
  saveBrand({ enabled: ev.target.checked }).catch((e) => {
    toast(e.message);
    ev.target.checked = !ev.target.checked;
  });
[["#brand-pos", "position"], ["#brand-size", "size_pct"], ["#brand-op", "opacity"], ["#brand-secs", "image_secs"]].forEach(([sel, key]) => {
  const el = bb.querySelector(sel);
  el.onchange = () => {
    const v = key === "position" ? el.value : Number(el.value);
    saveBrand({ [key]: v }).catch((e) => toast(e.message));
  };
});

// per-project switch
const pv2 = document.querySelector("#view-project");
const pb = document.createElement("div");
pb.className = "settings-group";
pb.innerHTML = `<h2>اللوجو والانترو</h2>
  <label><input type="checkbox" id="brand-off"> شيل اللوجو والانترو من الفيديو ده</label>`;
pv2.appendChild(pb);
let brandLastId = null;
async function loadProjectBrand() {
  if (!currentProject) return;
  const p = await api(`/api/projects/${currentProject.id}`);
  pb.querySelector("#brand-off").checked = !!p.brand_off;
  pb.querySelector("#brand-off").disabled = working(currentProject.status);
}
pb.querySelector("#brand-off").onchange = (ev) => {
  api(`/api/projects/${currentProject.id}/brand`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ off: ev.target.checked }),
  }).catch((e) => {
    toast(e.message);
    ev.target.checked = !ev.target.checked;
  });
};
setInterval(() => {
  if (currentProject && !pv2.classList.contains("hidden") && currentProject.id !== brandLastId) {
    brandLastId = currentProject.id;
    loadProjectBrand().catch(() => {});
  }
}, 700);

loadBrand().catch(() => {});
