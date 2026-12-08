#!/usr/bin/env bash
# Gera dist/index.html: app + adaptador de persistência local (localStorage).
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p dist
python3 - <<'PY'
s=open("index.html",encoding="utf-8").read()
shim=open("local/local-shim.js",encoding="utf-8").read()
meta='<meta name="gfa-ambiente" content="producao">'
assert meta in s, "meta gfa-ambiente não encontrada"
s=s.replace(meta,'<meta name="gfa-ambiente" content="local">',1)
anchor='<script src="https://cdnjs.cloudflare.com/ajax/libs/xlsx/'
i=s.index(anchor)
s=s[:i]+"<script>\n"+shim+"\n</script>\n"+s[i:]
open("dist/index.html","w",encoding="utf-8").write(s)
PY
touch dist/.nojekyll
echo "dist/index.html gerado"
