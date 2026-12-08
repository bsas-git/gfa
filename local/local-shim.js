/* GFA · modo local
   Substitui o runtime do artefato (claude.use) por uma implementação que guarda
   tudo no localStorage do navegador. Usado na versão de testes / GitHub Pages.
   Nada sai do navegador: cada pessoa, em cada navegador, tem a sua própria base. */
(function(){
  "use strict";
  if (window.claude && window.claude.use) return; // dentro do Claude: usa o runtime real
  try{ const m = document.querySelector('meta[name="gfa-ambiente"]'); if (m) m.setAttribute("content", "local"); }catch(e){}

  const KEY_DB = "gfa_local_db_v1", KEY_USERS = "gfa_local_users_v1", KEY_ME = "gfa_local_me_v1";
  const ls = {
    get(k, d){ try{ const v = localStorage.getItem(k); return v ? JSON.parse(v) : d; }catch(e){ return d; } },
    set(k, v){ try{ localStorage.setItem(k, JSON.stringify(v)); return true; }catch(e){ alert("Não foi possível gravar no armazenamento local do navegador (cota cheia?)."); return false; } }
  };
  const clone = v => v == null ? v : JSON.parse(JSON.stringify(v));

  /* ---------- usuários simulados ---------- */
  const DEFAULT_USERS = [
    { id: "u-admin",    name: "Administrador (local)", owner: true,  canWrite: true },
    { id: "u-gestor",   name: "Gestor de teste",       owner: false, canWrite: true },
    { id: "u-operador", name: "Operador de teste",     owner: false, canWrite: true },
    { id: "u-consulta", name: "Consulta de teste",     owner: false, canWrite: false }
  ];
  let users = ls.get(KEY_USERS, null);
  if (!Array.isArray(users) || !users.length){ users = DEFAULT_USERS; ls.set(KEY_USERS, users); }
  let meId = ls.get(KEY_ME, "u-admin");
  if (!users.some(u => u.id === meId)) meId = users[0].id;
  const me = () => users.find(u => u.id === meId);

  /* ---------- base de documentos ---------- */
  let data = ls.get(KEY_DB, {});
  // primeira execução: perfis dos usuários de teste
  if (!Object.keys(data).some(k => k.startsWith("perfis/"))){
    data["perfis/u-gestor"] = { uid: "u-gestor", perfil: "gestor", em: Date.now() };
    data["perfis/u-consulta"] = { uid: "u-consulta", perfil: "consulta", em: Date.now() };
    ls.set(KEY_DB, data);
  }
  const listeners = new Set();
  let pending = false;
  function persist(){ ls.set(KEY_DB, data); notify(); }
  function notify(){ if (pending) return; pending = true; setTimeout(() => { pending = false; listeners.forEach(l => { try{ l(); }catch(e){ console.error(e); } }); }, 0); }
  addEventListener("storage", e => { if (e.key === KEY_DB){ data = ls.get(KEY_DB, {}); notify(); } });

  const norm = p => String(p).replace(/^\/+|\/+$/g, "");
  const lastSeg = p => p.split("/").pop();
  const snapDoc = path => { const v = data[path]; return { id: lastSeg(path), ref: docRef(path), exists: v !== undefined, data: () => clone(v) }; };

  function docRef(path){
    path = norm(path);
    return {
      id: lastSeg(path), path,
      async get(){ return snapDoc(path); },
      async set(v, opt){ data[path] = (opt && opt.merge && data[path]) ? Object.assign({}, data[path], clone(v)) : clone(v); persist(); },
      async update(v){ if (data[path] === undefined) throw new Error("Documento inexistente: " + path); data[path] = Object.assign({}, data[path], clone(v)); persist(); },
      async delete(){ delete data[path]; persist(); },
      collection(sub){ return colRef(path + "/" + sub); },
      onSnapshot(cb, err){ const run = () => { try{ cb(snapDoc(path)); }catch(e){ err && err(e); } }; listeners.add(run); run(); return () => listeners.delete(run); }
    };
  }
  const OPS = {
    "==": (a,b) => a === b, "!=": (a,b) => a !== b, "<": (a,b) => a < b, "<=": (a,b) => a <= b,
    ">": (a,b) => a > b, ">=": (a,b) => a >= b,
    "in": (a,b) => Array.isArray(b) && b.includes(a), "not-in": (a,b) => Array.isArray(b) && !b.includes(a),
    "array-contains": (a,b) => Array.isArray(a) && a.includes(b)
  };
  const getField = (o, f) => String(f).split(".").reduce((x, k) => x == null ? undefined : x[k], o);
  function colRef(path, q){
    path = norm(path); q = q || { where: [], order: [], limit: 0 };
    const with_ = ch => colRef(path, Object.assign({}, q, ch));
    function run(){
      const pre = path + "/";
      let docs = Object.keys(data).filter(k => k.startsWith(pre) && !k.slice(pre.length).includes("/"));
      docs = docs.filter(k => q.where.every(([f, op, v]) => (OPS[op] || (() => false))(getField(data[k], f), v)));
      if (q.order.length) docs.sort((a, b) => { for (const [f, dir] of q.order){ const x = getField(data[a], f), y = getField(data[b], f); if (x === y) continue; return (x < y ? -1 : 1) * (dir === "desc" ? -1 : 1); } return 0; });
      else docs.sort();
      if (q.limit) docs = docs.slice(0, q.limit);
      const list = docs.map(snapDoc);
      return { docs: list, size: list.length, empty: !list.length, forEach: f => list.forEach(f) };
    }
    return {
      id: lastSeg(path), path,
      doc(id){ return docRef(path + "/" + (id || Math.random().toString(36).slice(2, 12))); },
      async add(v){ const r = this.doc(); await r.set(v); return r; },
      where(f, op, v){ return with_({ where: q.where.concat([[f, op, v]]) }); },
      orderBy(f, dir){ return with_({ order: q.order.concat([[f, dir || "asc"]]) }); },
      limit(n){ return with_({ limit: n }); },
      async get(){ return run(); },
      onSnapshot(cb, err){ const r = () => { try{ cb(run()); }catch(e){ err && err(e); } }; listeners.add(r); r(); return () => listeners.delete(r); }
    };
  }
  const db = { doc: docRef, collection: p => colRef(p) };

  /* ---------- usuário ---------- */
  const user = {
    async isOwner(){ return !!me().owner; },
    async id(){ return me().id; },
    async me(){ return { id: me().id, name: me().name }; },
    async can(perm){ return perm === "data.write" ? me().canWrite !== false : true; },
    async profiles(ids){ const o = {}; (ids || []).forEach(i => { const u = users.find(x => x.id === i); if (u) o[i] = { id: u.id, name: u.name }; }); return o; },
    async search(q){ const n = String(q || "").toLowerCase(); return users.filter(u => !n || u.name.toLowerCase().includes(n)).map(u => ({ id: u.id, name: u.name })); }
  };

  /* ---------- downloads ---------- */
  const downloads = {
    async save({ filename, data: payload }){
      const blob = payload instanceof Blob ? payload : new Blob([payload]);
      const a = document.createElement("a"); a.href = URL.createObjectURL(blob); a.download = filename || "arquivo";
      document.body.appendChild(a); a.click(); setTimeout(() => { URL.revokeObjectURL(a.href); a.remove(); }, 1500);
    }
  };

  window.claude = { use: async name => ({ db, user, downloads })[name] || Promise.reject(new Error("indisponível: " + name)) };

  /* ---------- barra do modo local ---------- */
  function exportJSON(){
    downloads.save({ filename: "GFA_LOCAL_" + new Date().toISOString().slice(0, 10) + ".json",
      data: new Blob([JSON.stringify({ gfa: "local", versao: 1, exportadoEm: new Date().toISOString(), usuarios: users, dados: data }, null, 1)], { type: "application/json" }) });
  }
  function importJSON(){
    const inp = document.createElement("input"); inp.type = "file"; inp.accept = ".json,application/json";
    inp.onchange = async () => {
      const f = inp.files[0]; if (!f) return;
      try{
        const j = JSON.parse(await f.text());
        const d = j && (j.dados || j.data);
        if (!d || typeof d !== "object") throw new Error("arquivo sem o bloco 'dados'");
        const n = Object.keys(d).length;
        const modo = confirm(`Importar ${n} documento(s) de "${f.name}".\n\nOK = SUBSTITUIR a base local atual\nCancelar = MESCLAR com a base atual`);
        data = modo ? d : Object.assign({}, data, d);
        if (Array.isArray(j.usuarios) && j.usuarios.length && modo){ users = j.usuarios; ls.set(KEY_USERS, users); }
        ls.set(KEY_DB, data); location.reload();
      }catch(e){ alert("Não foi possível importar: " + (e.message || e)); }
    };
    inp.click();
  }
  function clearAll(){
    if (!confirm("Apagar TODOS os dados locais deste navegador (municípios, IP, PP, parcelamentos, correções, lançamentos, perfis, auditoria)?\n\nExporte antes se quiser guardar uma cópia.")) return;
    localStorage.removeItem(KEY_DB); localStorage.removeItem(KEY_USERS); localStorage.removeItem(KEY_ME); location.reload();
  }
  function addUser(){
    const nome = prompt("Nome do novo usuário de teste:"); if (!nome) return;
    const u = { id: "u-" + Math.random().toString(36).slice(2, 9), name: nome.trim(), owner: false, canWrite: true };
    users.push(u); ls.set(KEY_USERS, users); alert("Usuário criado. Atribua o perfil em Configurações → Usuários e perfis (como Administrador)."); renderBar();
  }
  function renderBar(){
    const bar = document.getElementById("gfaLocalBar"); if (!bar) return;
    const bytes = (localStorage.getItem(KEY_DB) || "").length * 2;
    bar.innerHTML = `<b>MODO LOCAL</b><span>dados só neste navegador · ${Object.keys(data).length} doc. · ${(bytes / 1024).toFixed(0)} KB</span>
      <label>Usuário: <select id="gfaLocalUser">${users.map(u => `<option value="${u.id}"${u.id === meId ? " selected" : ""}>${u.name.replace(/</g, "&lt;")}${u.owner ? " (dono)" : ""}</option>`).join("")}</select></label>
      <button data-a="add">+ usuário</button><button data-a="exp">Exportar JSON</button><button data-a="imp">Importar JSON</button><button data-a="clr">Limpar</button>`;
    bar.querySelector("#gfaLocalUser").onchange = e => { ls.set(KEY_ME, e.target.value); location.reload(); };
    bar.querySelectorAll("button").forEach(b => b.onclick = () => ({ add: addUser, exp: exportJSON, imp: importJSON, clr: clearAll })[b.dataset.a]());
  }
  window.GFA_LOCAL = { exportJSON, importJSON, clearAll, addUser,
    info: () => ({ docs: Object.keys(data).length, kb: Math.round((localStorage.getItem(KEY_DB) || "").length * 2 / 1024), usuarios: users.length }) };
  /* versão local: sempre tema claro (remove as regras de modo escuro) */
  function forceLight(){
    try{
      for (const sh of document.styleSheets){ let rules; try{ rules = sh.cssRules; }catch(e){ continue; }
        for (let i = rules.length - 1; i >= 0; i--){ const r = rules[i];
          if (r.media && /prefers-color-scheme\s*:\s*dark/i.test(r.media.mediaText)) sh.deleteRule(i); } }
      document.documentElement.style.colorScheme = "light";
    }catch(e){}
  }
  forceLight();
  document.addEventListener("DOMContentLoaded", () => {
    forceLight();
    const st = document.createElement("style");
    st.textContent = `#gfaLocalBar{display:flex;gap:10px;align-items:center;flex-wrap:wrap;background:#1d4ed8;color:#fff;font-size:12.5px;padding:5px 12px}
      #gfaLocalBar span{opacity:.85}#gfaLocalBar select,#gfaLocalBar button{font:inherit;font-size:12px;border-radius:5px;border:1px solid #93c5fd;background:#fff;color:#1e3a8a;padding:2px 8px;cursor:pointer}
      #gfaLocalBar label{margin-left:auto}`;
    document.head.appendChild(st);
    const bar = document.createElement("div"); bar.id = "gfaLocalBar"; document.body.prepend(bar);
    renderBar(); listeners.add(renderBar);
  });
})();
