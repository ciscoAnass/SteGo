const $ = (id) => document.getElementById(id);

function setPill(text, kind="ready"){
  const pill = $("statusPill");
  pill.textContent = text;
  pill.style.color = (kind==="err") ? "var(--danger)" : "var(--muted)";
  pill.style.borderColor = (kind==="err") ? "rgba(220,38,38,.25)" : "var(--border)";
  pill.style.background = (kind==="err") ? "rgba(220,38,38,.06)" : "#f8fafc";
}

function show(el, yes){ el.classList.toggle("show", !!yes); }
function hideResult(el){ el.classList.add("hidden"); el.innerHTML=""; }
function showResult(el, html){ el.classList.remove("hidden"); el.innerHTML=html; }

function bytesToHuman(n){
  if (n < 1024) return `${n} B`;
  if (n < 1024*1024) return `${(n/1024).toFixed(1)} KB`;
  return `${(n/(1024*1024)).toFixed(2)} MB`;
}

function computeCapacity(width, height){
  const bits = width * height * 3;
  const bytes = Math.floor(bits / 8);
  const maxSecret = bytes - 89; // exact for payload v1: total = secret + 89
  return {bits, bytes, maxSecret};
}

async function getImageDimensions(file){
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file);
    const img = new Image();
    img.onload = () => {
      resolve({width: img.naturalWidth, height: img.naturalHeight});
      URL.revokeObjectURL(url);
    };
    img.onerror = () => {
      reject(new Error("Failed to load image"));
      URL.revokeObjectURL(url);
    };
    img.src = url;
  });
}

function utf8BytesLen(s){
  return new TextEncoder().encode(s).length;
}

function metaHTML(summary){
  return `
    <div class="meta">
      <div><b>Method:</b> ${summary.method} • <b>Version:</b> ${summary.version} • <b>Shuffled:</b> ${summary.shuffled ? "Yes" : "No"}</div>
      <div><b>Image:</b> ${summary.width}×${summary.height} • <b>Capacity:</b> ${bytesToHuman(summary.capacity_bytes)} • <b>Payload:</b> ${bytesToHuman(summary.payload_bytes)} • <b>Used:</b> ${summary.used_percent}%</div>
      <div><b>Max secret (this image):</b> ${bytesToHuman(summary.max_secret_bytes)}</div>
    </div>
  `;
}

// Tabs
document.querySelectorAll(".tab").forEach(btn => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach(b => b.classList.remove("active"));
    document.querySelectorAll(".tabPane").forEach(p => p.classList.remove("active"));
    btn.classList.add("active");
    $(btn.dataset.tab).classList.add("active");
    setPill("Ready");
  });
});

// Embed capacity hints
let embedDims = null;

$("embedImage").addEventListener("change", async () => {
  const f = $("embedImage").files[0];
  embedDims = null;
  if (!f) {
    $("capHint").textContent = "Choose an image to see capacity.";
    return;
  }
  try {
    const dim = await getImageDimensions(f);
    embedDims = dim;
    const cap = computeCapacity(dim.width, dim.height);
    if (cap.maxSecret < 0) {
      $("capHint").textContent = `Image ${dim.width}×${dim.height}. Capacity too small.`;
      return;
    }
    $("capHint").textContent = `Image ${dim.width}×${dim.height}. Capacity: ${bytesToHuman(cap.bytes)}. Max secret: ${bytesToHuman(cap.maxSecret)}.`;
    updateSecretHint();
  } catch (e) {
    $("capHint").textContent = "Failed to read image dimensions.";
  }
});

function updateSecretHint(){
  const s = $("secretText").value || "";
  const sz = utf8BytesLen(s);
  $("secretSizeHint").textContent = `${bytesToHuman(sz)} (UTF-8)`;
  if (embedDims){
    const cap = computeCapacity(embedDims.width, embedDims.height);
    const total = sz + 89;
    if (cap.bytes > 0){
      const pct = Math.min(100, Math.max(0, Math.round((total / cap.bytes) * 100)));
      $("secretSizeHint").textContent += ` • Estimated usage: ${pct}%`;
      if (sz > 100*1024) $("secretSizeHint").textContent += " • (over 100 KB limit)";
      if (sz > cap.maxSecret) $("secretSizeHint").textContent += " • (over capacity)";
    }
  }
}
$("secretText").addEventListener("input", updateSecretHint);
updateSecretHint();

function disableEmbed(disabled){
  $("btnEmbed").disabled = disabled;
  $("btnClearEmbed").disabled = disabled;
  $("embedImage").disabled = disabled;
  $("secretText").disabled = disabled;
  $("embedPass").disabled = disabled;
  $("embedPass2").disabled = disabled;
  $("outputName").disabled = disabled;
  $("shufflePositions").disabled = disabled;
  show($("embedProgress"), disabled);
}

function disableExtract(disabled){
  $("btnExtract").disabled = disabled;
  $("btnClearExtract").disabled = disabled;
  $("extractImage").disabled = disabled;
  $("extractPass").disabled = disabled;
  $("btnCopy").disabled = disabled;
  $("btnSaveTxt").disabled = disabled;
  show($("extractProgress"), disabled);
}

$("btnClearEmbed").addEventListener("click", () => {
  $("embedImage").value = "";
  $("secretText").value = "";
  $("embedPass").value = "";
  $("embedPass2").value = "";
  $("outputName").value = "";
  $("shufflePositions").checked = true;
  embedDims = null;
  $("capHint").textContent = "Choose an image to see capacity.";
  updateSecretHint();
  hideResult($("embedResult"));
  setPill("Ready");
});

$("btnClearExtract").addEventListener("click", () => {
  $("extractImage").value = "";
  $("extractPass").value = "";
  $("extractedText").value = "";
  hideResult($("extractResult"));
  setPill("Ready");
});

// Embed
$("btnEmbed").addEventListener("click", async () => {
  hideResult($("embedResult"));
  setPill("Working…");

  const file = $("embedImage").files[0];
  const secret = $("secretText").value || "";
  const pass = $("embedPass").value || "";
  const pass2 = $("embedPass2").value || "";
  const outputName = $("outputName").value || "";
  const shuffled = $("shufflePositions").checked;

  if (!file) {
    showResult($("embedResult"), `<span class="badge err">Error</span> Please choose an image.`);
    setPill("Error", "err");
    return;
  }
  if (!secret.trim()) {
    showResult($("embedResult"), `<span class="badge err">Error</span> Secret text is empty.`);
    setPill("Error", "err");
    return;
  }
  if (!pass) {
    showResult($("embedResult"), `<span class="badge err">Error</span> Password is required.`);
    setPill("Error", "err");
    return;
  }
  if (pass !== pass2) {
    showResult($("embedResult"), `<span class="badge err">Error</span> Passwords do not match.`);
    setPill("Error", "err");
    return;
  }
  if (utf8BytesLen(secret) > 100*1024) {
    showResult($("embedResult"), `<span class="badge err">Error</span> Secret too large (max 100 KB).`);
    setPill("Error", "err");
    return;
  }
  if (embedDims) {
    const cap = computeCapacity(embedDims.width, embedDims.height);
    if (utf8BytesLen(secret) > cap.maxSecret) {
      showResult($("embedResult"), `<span class="badge err">Error</span> Not enough capacity. Try a larger image or PNG.`);
      setPill("Error", "err");
      return;
    }
  }

  disableEmbed(true);

  try {
    const fd = new FormData();
    fd.append("image", file);
    fd.append("secret", secret);
    fd.append("password", pass);
    fd.append("confirm", pass2);
    fd.append("outputName", outputName);
    fd.append("shuffled", shuffled ? "1" : "0");

    const res = await fetch("/api/embed", { method: "POST", body: fd });
    const data = await res.json();

    if (!data.ok) {
      showResult($("embedResult"), `<span class="badge err">Error</span> ${data.error || "Embedding failed."}`);
      setPill("Error", "err");
      return;
    }

    const dl = data.download_url;
    const filename = data.filename;
    const serverPath = data.server_path || "";
    const sum = data.summary;

    const msg = `
      <div><span class="badge ok">Success</span> Embedded and ready to download.</div>
      ${serverPath ? `<div class="meta"><b>Server path:</b> <code>${serverPath}</code></div>` : ""}
      <div class="row" style="margin-top:10px">
        <a class="btn primary" href="${dl}" download="${filename}">Download PNG</a>
      </div>
      ${metaHTML(sum)}
    `;
    showResult($("embedResult"), msg);
    setPill("Done");
  } catch (e) {
    showResult($("embedResult"), `<span class="badge err">Error</span> Network or server error.`);
    setPill("Error", "err");
  } finally {
    disableEmbed(false);
  }
});

// Extract
$("btnExtract").addEventListener("click", async () => {
  hideResult($("extractResult"));
  $("extractedText").value = "";
  setPill("Working…");

  const file = $("extractImage").files[0];
  const pass = $("extractPass").value || "";

  if (!file) {
    showResult($("extractResult"), `<span class="badge err">Error</span> Please choose an image.`);
    setPill("Error", "err");
    return;
  }
  if (!pass) {
    showResult($("extractResult"), `<span class="badge err">Error</span> Password is required.`);
    setPill("Error", "err");
    return;
  }

  disableExtract(true);

  try {
    const fd = new FormData();
    fd.append("image", file);
    fd.append("password", pass);

    const res = await fetch("/api/extract", { method: "POST", body: fd });
    const data = await res.json();

    if (!data.ok) {
      showResult($("extractResult"), `<span class="badge err">Error</span> ${data.error || "Extraction failed."}`);
      setPill("Error", "err");
      return;
    }

    $("extractedText").value = data.secret || "";
    const sum = data.summary;

    const msg = `
      <div><span class="badge ok">Success</span> Secret extracted.</div>
      ${metaHTML(sum)}
    `;
    showResult($("extractResult"), msg);
    setPill("Done");
  } catch (e) {
    showResult($("extractResult"), `<span class="badge err">Error</span> Network or server error.`);
    setPill("Error", "err");
  } finally {
    disableExtract(false);
  }
});

$("btnCopy").addEventListener("click", async () => {
  const text = $("extractedText").value || "";
  if (!text) return;
  try {
    await navigator.clipboard.writeText(text);
    setPill("Copied");
    setTimeout(()=>setPill("Ready"), 800);
  } catch {
    setPill("Copy failed", "err");
  }
});

$("btnSaveTxt").addEventListener("click", () => {
  const text = $("extractedText").value || "";
  if (!text) return;
  const blob = new Blob([text], {type: "text/plain;charset=utf-8"});
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = "secret.txt";
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(()=>URL.revokeObjectURL(a.href), 1000);
});
