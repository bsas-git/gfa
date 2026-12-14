#!/usr/bin/env bash
# Depois de aprovar uma mudança de interface (homologacao -> main), propaga para as
# branches derivadas: go-sqlite (servidor Go) e desktop-wails (aplicativo desktop).
# Uso: scripts/sync-branches.sh [--sem-push]
set -euo pipefail
if [ "${BASH_SOURCE[0]}" != "/tmp/gfa-sync-branches.sh" ]; then
  REPO=$(cd "$(dirname "$0")/.." && pwd); cp "$0" /tmp/gfa-sync-branches.sh
  GFA_REPO=$REPO exec bash /tmp/gfa-sync-branches.sh "$@"
fi
cd "${GFA_REPO:?}"
PUSH=1; [ "${1:-}" = "--sem-push" ] && PUSH=0
export GOTOOLCHAIN=local no_proxy=localhost NO_PROXY=localhost
G=(git -c user.name="bsas-git" -c user.email="bsas-git@users.noreply.github.com")
[ -z "$(git status --porcelain --untracked-files=no)" ] || { echo "árvore de trabalho com alterações; faça commit antes"; exit 1; }
orig=$(git branch --show-current)
trap 'git checkout -q "$orig"' EXIT
git fetch -q origin

sync() { # branch  branch-pai
  local br=$1 pai=$2
  git checkout -q "$br"
  "${G[@]}" merge -q "$pai" -m "Atualiza com $pai" || { echo "CONFLITO em $br ao mesclar $pai — resolva manualmente"; exit 1; }
  ./scripts/sync-web.sh >/dev/null
  go vet ./internal/... ./cmd/gfa
  go test ./internal/... 2>&1 | grep -v 'no test files' || true
  if [ "$br" = desktop-wails ]; then make -s desktop-windows; echo "GFA.exe: $(sha256sum bin/GFA.exe | cut -c1-64)"; fi
  git add web
  git diff --cached --quiet || "${G[@]}" commit -qm "Regenera web/index.html com a interface atual

Co-Authored-By: Claude Sonnet 5.5 <noreply@anthropic.com>
Claude-Session: https://claude.ai/code/session_01DjV1efkop2Sx7Szcx7YDYb"
  [ $PUSH = 1 ] && git -c push.negotiate=true push -q origin "$br"
  echo "$br em $(git rev-parse --short HEAD)"
}
sync go-sqlite main
sync desktop-wails go-sqlite
