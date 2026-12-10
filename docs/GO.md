# GFA em Go + SQLite (branch `go-sqlite`)

Mesma interface e mesmas regras de negócio do GFA, agora servida por um binário Go com banco **SQLite**
(um único arquivo, `gfa.db`). Não depende do Claude, do GitHub Pages nem de internet para os dados.

## Como funciona

```
navegador ── index.html (o mesmo app) ── gfa-shim.js ──HTTP/SSE──▶ servidor Go ──▶ SQLite (gfa.db)
```

- O app continua falando `db.doc()/collection()/onSnapshot()`; o `gfa-shim.js` traduz isso para a API do servidor
  (no lugar do `localStorage` da versão local e do banco do artefato).
- **Login por usuário e senha** (PBKDF2-SHA256, sessão em cookie HttpOnly, bloqueio após 8 falhas/10 min).
- **Regras de acesso aplicadas no servidor** (espelham `capabilities.json`): `perfis` só o administrador grava;
  `config` só o administrador grava; `senhas` só o próprio usuário (ou admin); `auditoria` só grava a própria;
  perfil `consulta` não grava; `bloqueado` não lê dados. O dono (`owner`) é sempre administrador.
- **Tempo real**: alterações de um usuário aparecem para os demais via SSE.
- Modelo de dados: tabela `docs(path, parent, id, data JSON, updated)` com os mesmos caminhos descritos em
  `docs/DADOS.md`; `users` e `sessions` à parte. Os valores continuam em JSON (`json_valid` garantido).

## Requisitos

Go 1.24+. O acesso ao SQLite usa o driver Go puro [`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite)
(**sem cgo**): não precisa de `gcc` nem de `libsqlite3-dev`, e o binário sai estático (`CGO_ENABLED=0`),
pronto para copiar para o servidor. Dependências em `go.mod`/`go.sum` (baixadas por `go mod download`).

A planilha usa a biblioteca SheetJS por CDN (cdnjs); em rede sem internet, hospede o `xlsx.full.min.js`
localmente e ajuste a tag `<script>` em `index.html`.

## Uso

```bash
make build                      # gera bin/gfa (embute a interface)
./bin/gfa serve                 # http://localhost:8080 ; no 1º start cria o usuário admin e mostra a senha
GFA_ADMIN_PASSWORD=...  ./bin/gfa serve        # define a senha inicial
./bin/gfa serve -addr :443 -secure-cookie      # atrás de HTTPS (proxy reverso), cookie Secure

./bin/gfa user add -login maria -name "Maria Souza"      # cria usuário (senha gerada)
./bin/gfa user passwd -login maria
./bin/gfa user disable -login maria
./bin/gfa user list
```

Depois do login, o administrador atribui o perfil em **Configurações → Usuários e perfis**
(o `id` do usuário é o login em minúsculas).

### Migrar dados

```bash
./bin/gfa import GFA_LOCAL_2026-12-10.json     # JSON exportado da versão local (ou deste servidor)
./bin/gfa import -replace backup.json          # substitui toda a base
./bin/gfa export backup.json                   # cópia completa (também no botão "Exportar base" da barra)
```

Para exportar do artefato do Claude, use o recurso de exportação da versão em produção e converta para o
formato `{ "dados": { "caminho": {...} } }`.

### Backup

`sqlite3 gfa.db ".backup 'backup.db'"` (seguro com o servidor rodando; o banco usa WAL) ou `gfa export`.

## Desenvolvimento

- `index.html` (raiz) continua sendo a fonte da interface. Depois de alterá-lo, rode `make web`
  (gera `web/index.html`, trocando o carregador do modo local pelo adaptador do servidor).
- `make test` roda `go vet` e os testes (armazenamento, consultas, usuários/sessões e regras de acesso).

## Limitações conhecidas

- O banco guarda documentos JSON (mesmo modelo do app); um esquema relacional (tabelas por entidade, chaves
  estrangeiras, consultas SQL de relatório) é uma evolução futura, discutida em "Banco de dados para uso futuro".
- Não há tela de cadastro de usuários com senha: o cadastro é pela linha de comando (`gfa user add`).
- Um processo e um arquivo SQLite: adequado para a equipe da arrecadação; para vários servidores, migrar para PostgreSQL.
