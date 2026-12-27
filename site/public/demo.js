(() => {
  const box = document.getElementById("try");
  if (!box) return;
  const cv = box.querySelector("canvas"), g = cv.getContext("2d");
  const wrap = box.querySelector(".wrap"), msg = box.querySelector(".msg");
  const ROWS = 31;
  let cols = 100, dpr = 1, ready = false, started = false;
  const hex = (u) => "#" + (u & 0xffffff).toString(16).padStart(6, "0");

  function fit() {
    const avail = wrap.clientWidth - 8;
    const cw = avail >= 800 ? 8 : Math.max(5, Math.floor(avail / 80));
    cols = Math.max(80, Math.min(100, Math.floor(avail / cw)));
    dpr = window.devicePixelRatio || 1;
    const w = Math.round(cw * dpr), h = w * 2;
    cv.width = cols * w; cv.height = ROWS * h;
    cv.style.width = (cols * w) / dpr + "px"; cv.style.height = (ROWS * h) / dpr + "px";
    if (ready) whaletop.size(cols, ROWS);
  }

  function draw() {
    const f = whaletop.frame(), v = new DataView(f.cells.buffer);
    const cw = cv.width / f.w, ch = cv.height / f.h, h2 = ch / 2, lw = Math.max(1, Math.round(dpr)), mid = Math.floor(cw / 2);
    g.fillStyle = "#0f1419"; g.fillRect(0, 0, cv.width, cv.height);
    g.textBaseline = "middle";
    const size = Math.round(ch * 0.78), normal = size + 'px "JetBrains Mono", ui-monospace, monospace', bold = "700 " + normal;
    let font = "";
    for (let i = 0, n = f.w * f.h; i < n; i++) {
      const o = i * 16, code = v.getUint32(o, true), fg = v.getUint32(o + 4, true), bg = v.getUint32(o + 8, true), b = v.getUint32(o + 12, true);
      const x = (i % f.w) * cw, y = Math.floor(i / f.w) * ch;
      if (bg & 0x1000000) { g.fillStyle = hex(bg); g.fillRect(x, y, cw, ch); }
      if (code === 32) continue;
      g.fillStyle = fg & 0x1000000 ? hex(fg) : "#c5cdd6";
      switch (code) {
        case 0x2580: g.fillRect(x, y, cw, h2); continue;
        case 0x2584: g.fillRect(x, y + h2, cw, h2); continue;
        case 0x2588: g.fillRect(x, y, cw, ch); continue;
        case 0x2502: g.fillRect(x + mid, y, lw, ch); continue;
        case 0x2500: g.fillRect(x, y + h2, cw, lw); continue;
      }
      const want = b ? bold : normal;
      if (want !== font) { g.font = want; font = want; }
      g.fillText(String.fromCodePoint(code), x, y + h2 + dpr, cw + dpr);
    }
  }

  window.whaletopReady = () => {
    ready = true;
    msg.remove();
    fit();
    let last = 0;
    const loop = (now) => { if (now - last > 1000 / 12) { last = now; draw(); } requestAnimationFrame(loop); };
    requestAnimationFrame(loop);
  };

  const cell = (e) => {
    const r = cv.getBoundingClientRect();
    return [Math.floor(((e.clientX - r.left) / r.width) * cols), Math.floor(((e.clientY - r.top) / r.height) * ROWS)];
  };
  const names = { ArrowUp: "up", ArrowDown: "down", ArrowLeft: "left", ArrowRight: "right", Enter: "enter", Escape: "esc", Delete: "delete", Backspace: "backspace", PageUp: "pgup", PageDown: "pgdown" };
  cv.addEventListener("keydown", (e) => {
    if (!ready || e.ctrlKey || e.metaKey || e.altKey) return;
    let k = e.key === "Tab" ? (e.shiftKey ? "shift+tab" : "tab") : names[e.key] || (e.key.length === 1 ? e.key : null);
    if (!k || k === "q") return;
    e.preventDefault(); whaletop.key(k);
  });
  cv.addEventListener("mousemove", (e) => { if (ready) whaletop.move(...cell(e)); });
  cv.addEventListener("mouseleave", () => { if (ready) whaletop.move(-1, -1); });
  cv.addEventListener("click", (e) => { if (ready) { whaletop.click(...cell(e)); cv.focus({ preventScroll: true }); } });
  box.querySelectorAll("[data-key]").forEach((b) => b.addEventListener("click", () => { if (ready) whaletop.key(b.dataset.key); }));
  box.querySelector("[data-do=crash]").addEventListener("click", () => { if (ready) whaletop.crash(); });
  new ResizeObserver(() => { if (ready) fit(); }).observe(wrap);

  function start() {
    if (started) return;
    started = true;
    msg.textContent = "Starting Whaletop…";
    const go = new Go();
    const fetchIt = () => fetch("whaletop.wasm").then((r) => r.arrayBuffer()).then((b) => WebAssembly.instantiate(b, go.importObject));
    const load = WebAssembly.instantiateStreaming ? WebAssembly.instantiateStreaming(fetch("whaletop.wasm"), go.importObject).catch(fetchIt) : fetchIt();
    load.then((r) => go.run(r.instance)).catch((err) => { msg.textContent = "Whaletop couldn't start in this browser: " + err.message; });
  }
  new IntersectionObserver((es, io) => { if (es.some((e) => e.isIntersecting)) { io.disconnect(); start(); } }, { rootMargin: "300px" }).observe(box);
})();
