/* GFA · adaptador de servidor
   Implementa o runtime claude.use("db"|"user"|"downloads") sobre a API HTTP do servidor Go
   (persistência em SQLite). O app não muda: ele continua falando db.doc()/collection()/onSnapshot(). */
(function () {
  "use strict";
  if (window.claude && window.claude.use) return;
  const CLIENT = Math.random().toString(36).slice(2) + Date.now().toString(36);
  const clone = v => (v == null ? v : JSON.parse(JSON.stringify(v)));
  const norm = p => String(p).replace(/^\/+|\/+$/g, "");
  const lastSeg = p => p.split("/").pop();
  const parentOf = p => p.split("/").slice(0, -1).join("/");

  async function api(method, url, body) {
    const r = await fetch(url, {
      method, credentials: "same-origin",
      headers: { "Content-Type": "application/json", "X-GFA": "1", "X-Client": CLIENT },
      body: body === undefined ? undefined : JSON.stringify(body)
    });
    if (r.status === 401) { location.href = "/login"; throw new Error("sessão expirada"); }
    let j = null; try { j = await r.json(); } catch (e) {}
    if (!r.ok) throw new Error((j && j.error) || ("HTTP " + r.status));
    return j;
  }

  /* ---------- ouvintes (onSnapshot) ---------- */
  const listeners = new Set(); // {kind:"doc"|"col", path, run}
  function relevant(l, p) { return l.kind === "doc" ? l.path === p : l.path === parentOf(p); }
  function refresh(p) { return Promise.all([...listeners].filter(l => relevant(l, p)).map(l => l.run())); }
  function refreshAll() { return Promise.all([...listeners].map(l => l.run())); }
  const timers = new Map();
  function refreshSoon(p) {
    clearTimeout(timers.get(p));
    timers.set(p, setTimeout(() => { timers.delete(p); refresh(p); }, 30));
  }
  let es, opened = false;
  function connect() {
    if (me && me.desktop) return; // um único usuário: sem eventos de outros clientes
    es = new EventSource("/api/events?client=" + CLIENT);
    es.onmessage = e => { try { refreshSoon(JSON.parse(e.data)); } catch (x) {} };
    es.onopen = () => { if (opened) refreshAll(); opened = true; };
    es.onerror = () => { fetch("/api/me", { credentials: "same-origin" }).then(r => { if (r.status === 401) location.href = "/login"; }).catch(() => {}); };
  }

  function addListener(kind, path, fetcher, cb, err) {
    let seq = 0;
    const l = { kind, path, run: async () => {
      const my = ++seq;
      try { const v = await fetcher(); if (my === seq) cb(v); }
      catch (e) { if (my === seq) { err ? err(e) : console.error(e); } }
    } };
    listeners.add(l); l.run();
    return () => listeners.delete(l);
  }

  /* ---------- documentos ---------- */
  function snap(path, exists, data) {
    return { id: lastSeg(path), ref: docRef(path), exists, data: () => clone(data) };
  }
  function docRef(path) {
    path = norm(path);
    const get = async () => { const r = await api("GET", "/api/doc?path=" + encodeURIComponent(path)); return snap(path, r.exists, r.data); };
    const write = async (method, body) => { await api(method, "/api/doc?path=" + encodeURIComponent(path), body); await refresh(path); };
    return {
      id: lastSeg(path), path, get,
      set: (v, opt) => write("PUT", { data: v, merge: !!(opt && opt.merge) }),
      update: v => write("PATCH", { data: v }),
      delete: async () => { await api("DELETE", "/api/doc?path=" + encodeURIComponent(path)); await refresh(path); },
      collection: sub => colRef(path + "/" + sub),
      onSnapshot: (cb, err) => addListener("doc", path, get, cb, err)
    };
  }
  function colRef(path, q) {
    path = norm(path); q = q || { where: [], order: [], limit: 0 };
    const with_ = ch => colRef(path, Object.assign({}, q, ch));
    const run = async () => {
      const r = await api("POST", "/api/query", { path, where: q.where, order: q.order, limit: q.limit });
      const list = r.docs.map(d => snap(path + "/" + d.id, true, d.data));
      return { docs: list, size: list.length, empty: !list.length, forEach: f => list.forEach(f) };
    };
    return {
      id: lastSeg(path), path,
      doc: id => docRef(path + "/" + (id || Math.random().toString(36).slice(2, 12))),
      async add(v) { const r = this.doc(); await r.set(v); return r; },
      where: (f, op, v) => with_({ where: q.where.concat([[f, op, v]]) }),
      orderBy: (f, dir) => with_({ order: q.order.concat([[f, dir || "asc"]]) }),
      limit: n => with_({ limit: n }),
      get: run,
      onSnapshot: (cb, err) => addListener("col", path, run, cb, err)
    };
  }
  const db = { doc: docRef, collection: p => colRef(p) };

  /* ---------- usuário ---------- */
  let me = null, users = [];
  const user = {
    isOwner: async () => !!me.owner,
    id: async () => me.id,
    me: async () => ({ id: me.id, name: me.name }),
    can: async perm => perm === "data.write" ? !["consulta", "bloqueado"].includes(me.perfil) : true,
    async profiles(ids) {
      if ((ids || []).some(i => !users.some(u => u.id === i))) users = await api("GET", "/api/users");
      const o = {}; (ids || []).forEach(i => { const u = users.find(x => x.id === i); if (u) o[i] = { id: u.id, name: u.name }; }); return o;
    },
    async search(q) {
      users = await api("GET", "/api/users"); const n = String(q || "").toLowerCase();
      return users.filter(u => !n || u.name.toLowerCase().includes(n)).map(u => ({ id: u.id, name: u.name }));
    }
  };

  const downloads = {
    async save({ filename, data: payload }) {
      if (me && me.desktop) { // aplicativo desktop: diálogo nativo "Salvar como"
        const b = payload instanceof Blob ? payload : new Blob([payload]);
        const r = await fetch("/api/save?filename=" + encodeURIComponent(filename || "arquivo"), { method: "POST", headers: { "X-GFA": "1" }, body: b });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) alert("Não foi possível salvar: " + (j.error || r.status));
        return;
      }
      const blob = payload instanceof Blob ? payload : new Blob([payload]);
      const a = document.createElement("a"); a.href = URL.createObjectURL(blob); a.download = filename || "arquivo";
      document.body.appendChild(a); a.click(); setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1500);
    }
  };

  /* ---------- barra superior ---------- */
  function bar() {
    const st = document.createElement("style");
    st.textContent = "#gfaSrvBar{display:flex;gap:12px;align-items:center;background:#0f172a;color:#e2e8f0;font:12.5px system-ui,sans-serif;padding:5px 12px}#gfaSrvBar span{opacity:.8}#gfaSrvBar button{font:inherit;font-size:12px;border-radius:5px;border:1px solid #475569;background:transparent;color:#e2e8f0;padding:2px 9px;cursor:pointer}#gfaSrvBar .sp{flex:1}";
    document.head.appendChild(st);
    const b = document.createElement("div"); b.id = "gfaSrvBar";
    const admin = me.perfil === "administrador";
    b.innerHTML = `<b>GFA</b><span>${me.desktop ? "desktop · arquivo local" : "servidor · SQLite"}</span><span class="sp"></span><span></span>${admin ? '<button data-a="exp">Exportar base (JSON)</button>' : ""}${admin && me.desktop ? '<button data-a="imp">Importar base (JSON)</button>' : ""}${me.desktop ? "" : '<button data-a="out">Sair</button>'}`;
    b.children[3].textContent = me.desktop ? me.dbPath : me.name + " (" + me.perfil + ")";
    b.children[3].title = me.desktop ? "Arquivo do banco de dados" : "";
    b.onclick = async e => {
      const a = e.target.dataset && e.target.dataset.a;
      if (a === "out") { await fetch("/api/logout", { method: "POST", headers: { "X-GFA": "1" } }); location.href = "/login"; }
      if (a === "exp") {
        if (!me.desktop) { location.href = "/api/export"; return; }
        const r = await fetch("/api/export", { credentials: "same-origin" });
        downloads.save({ filename: "GFA_dados_" + new Date().toISOString().slice(0, 10) + ".json", data: await r.blob() });
      }
      if (a === "imp") {
        const inp = document.createElement("input"); inp.type = "file"; inp.accept = ".json,application/json";
        inp.onchange = async () => {
          const f = inp.files[0]; if (!f) return;
          const sub = confirm('Importar "' + f.name + '".\n\nOK = SUBSTITUIR toda a base atual\nCancelar = MESCLAR com a base atual');
          try { const j = await api("POST", "/api/import" + (sub ? "?replace=1" : ""), JSON.parse(await f.text())); alert(j.importados + " documento(s) importado(s)."); location.reload(); }
          catch (x) { alert("Não foi possível importar: " + x.message); }
        };
        inp.click();
      }
    };
    document.body.prepend(b);
  }

  window.claude = { use: async name => ({ db, user, downloads })[name] || Promise.reject(new Error("indisponível: " + name)) };
  /* O app só chama claude.use depois de carregar; o usuário precisa estar pronto antes. */
  const ready = (async () => { me = await api("GET", "/api/me"); users = await api("GET", "/api/users"); connect(); })();
  const use0 = window.claude.use;
  window.claude.use = async n => { await ready; return use0(n); };
  document.addEventListener("DOMContentLoaded", () => ready.then(bar).catch(() => {}));
  window.GFA_SERVER = { refreshAll };
})();
