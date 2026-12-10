# GFA Desktop (branch `desktop-wails`)

Aplicativo de desktop: **uma janela nativa** (Wails, usa o WebView2 do Windows) com a mesma interface do GFA e
o banco **SQLite em um arquivo local**. Sem servidor, sem porta de rede, sem tela de login.

```
GFA.exe ── janela (WebView2) ── interface HTML ──(em processo)──▶ Go ──▶ gfa.db  (%AppData%\GFA\gfa.db)
```

## Compilar

Go 1.24+. Não precisa de gcc nem do CLI do Wails para o Windows:

```bash
make desktop-windows        # gera bin/GFA.exe (a partir de Linux, macOS ou Windows)
```

O workflow `.github/workflows/desktop.yml` faz o mesmo no GitHub e publica o `GFA.exe` como artefato.

Linux/macOS exigem as bibliotecas de WebView do sistema (ex.: `libwebkit2gtk-4.1-dev`) e o CLI `wails`
(`wails build -tags desktop`); só o alvo Windows foi preparado aqui.

## Uso

- Execute `GFA.exe`. O banco é criado em `%AppData%\GFA\gfa.db` (ou no caminho de `GFA_DB`).
  O caminho aparece na barra superior do app.
- Há um único usuário local, com perfil de administrador (a gestão de usuários e perfis do app deixa de ter efeito).
- **Salvar arquivos** (PDF, planilhas, exportações) abre o diálogo "Salvar como" do Windows.
- **Backup**: barra superior → *Exportar base (JSON)*, ou copie o arquivo `gfa.db` com o app fechado.
- **Restaurar / migrar**: *Importar base (JSON)* aceita o JSON da versão local, do servidor ou do próprio desktop
  (substituir ou mesclar).
- Para testar a interface desktop sem Windows: `gfa serve -simular-desktop` (abre http://127.0.0.1:8080 sem login).

## Limites

- Um arquivo SQLite por computador/usuário. **Não coloque `gfa.db` em pasta de rede compartilhada** para uso
  simultâneo: o SQLite pode corromper. Para várias pessoas ao mesmo tempo use a versão servidor (`go-sqlite`).
- A leitura de planilhas ainda carrega o SheetJS pela internet (cdnjs).
- O executável não é assinado digitalmente; o Windows SmartScreen pode avisar na primeira execução.
