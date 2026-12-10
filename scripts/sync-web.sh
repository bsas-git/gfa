#!/usr/bin/env bash
# Gera web/index.html a partir do index.html da raiz (o app em si não muda):
# troca o carregador do modo local pelo adaptador do servidor Go.
set -euo pipefail
cd "$(dirname "$0")/.."
python3 - <<'PY'
import re
s=open("index.html",encoding="utf-8").read()
pat=re.compile(r'<script>/\* versão local.*?</script>\n',re.S)
assert len(pat.findall(s))==1,"carregador local não encontrado"
s=pat.sub('<script src="/gfa-shim.js"></script>\n',s,1)
open("web/index.html","w",encoding="utf-8").write(s)
PY
echo "web/index.html gerado"
