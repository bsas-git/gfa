# GFA — Gestão de informações de arrecadação e faturamento


> **Branch `desktop-wails`:** aplicativo de desktop (janela nativa + arquivo SQLite local). Veja [docs/DESKTOP.md](docs/DESKTOP.md).
> **Branch `go-sqlite`:** versão com servidor Go + SQLite. Veja [docs/GO.md](docs/GO.md).

Aplicação web de página única (um `index.html`) para importar e acompanhar dados de
**Iluminação Pública (IP)** e **Prédios Públicos (PP)** por competência e município.

Publicada como artefato no Claude:
https://claude.ai/artifact/4eRTHsWZz4uGYKUwodC4dB

## Abas

| Aba | O que faz |
|---|---|
| **IP** | Importa planilha XLSX/CSV do convênio (colunas COMPETENCIA … ANALISE), grid com filtros, totais, resumo por responsável, exportação e impressão. |
| **PP** | Relatório por competência e município: total faturas (editável), corrigidos, parcelamentos de PRÉDIOS ativos, outros débitos/créditos e total. Botão *Nova competência*. |
| **Parcelamentos** | Cadastro (modal) com entrada, parcelas, início/fim; encerramento restrito por perfil, com senha e motivo. |
| **PP Correções** | Competência, município, UC/CC, valor atual, valor corrigido (opcional), comentários com data/hora. |
| **Créditos/Débitos** | Lançamentos por competência e município com tipo, valor e motivo. |
| **Configurações** | Meu acesso · Usuários e perfis (admin) · colunas de impressão (IP e PP) · lista de municípios. |
| **Auditagem** | Só Administrador: sessões (acesso, saída, erros de senha) e alterações de dados (valor antigo × novo). |

## Regras de cálculo

- **Total PP** = total faturas + Σ(valor corrigido − valor atual) das correções + parcelamentos de PRÉDIOS ativos na competência + outros débitos − outros créditos.
- Parcelamento ativo na competência: situação ATIVO e `início ≤ competência ≤ fim`.
- COMPETENCIA no formato `AAAACC` (ano + ciclo), ex.: `202609`.
- PARCEIRO NEGOCIO casa com COD_PARC da lista de municípios (zeros à esquerda ignorados).

## Perfis

Gestão em Configurações → Usuários e perfis (somente Administrador): lista de usuários conhecidos, perfil, origem, senha de confirmação, último acesso, bloqueio e matriz de permissões. Ninguém altera o próprio perfil.

Na aba PP, competências não abertas exibem o datagrid vazio.

| Perfil | Permissões |
|---|---|
| Consulta | visualiza, exporta, imprime |
| Operador | + importa IP, edita PP, cadastra parcelamentos, correções e créditos/débitos |
| Gestor | + encerra parcelamentos |
| Administrador | + municípios, perfis, colunas de impressão, exclusão de competências, redefinição de senhas, Auditagem |
| Bloqueado | sem acesso a nenhuma aba (o dono não pode ser bloqueado) |

O dono do artefato é sempre Administrador.

## Arquivos

- `index.html` — a aplicação inteira (HTML, CSS e JS).
- `capabilities.json` — declaração de capacidades do artefato (banco, usuário, downloads) com as regras de acesso.
- `docs/DADOS.md` — estrutura das coleções no banco do artefato.

## Ambientes

| Ambiente | Ramo | Artefato (slug) | `<meta name="gfa-ambiente">` |
|---|---|---|---|
| Produção | `main` | `1d85015e-5a7f-4fda-bea9-896dd2141956` | `producao` |
| Homologação | `homologacao` | ver `AMBIENTES.md` | `homologacao` (faixa laranja no topo) |

Cada artefato tem o seu próprio banco de dados: o que se cadastra em homologação não aparece em produção.

## Fluxo de alteração

1. A alteração é feita e commitada em `homologacao`.
2. O `index.html` é publicado no artefato de homologação com `gfa-ambiente` = `homologacao`.
3. Aprovada, `homologacao` é mesclado em `main` (sem pull request) e o `index.html` de `main` é publicado no artefato de produção, com `gfa-ambiente` = `producao`.
4. Se as regras de acesso mudarem, atualize `capabilities.json` e declare-as nos dois artefatos.

- **Importação de IP:** aceita várias planilhas de uma vez. Para cada competência + município já lançado, o sistema mostra valores atuais x novos e só substitui após confirmação; cancelar não importa nada. Municípios que não estão na planilha permanecem na competência.

## Versão local (testes) e GitHub Pages

A versão local é a mesma aplicação com um adaptador (`local/local-shim.js`) que substitui o armazenamento compartilhado do Claude pelo `localStorage` do navegador.

- **Gerar:** `bash local/build.sh` → `dist/index.html` (arquivo único; abre direto no navegador, inclusive via `file://`).
- **Dados:** ficam só no navegador de quem usa — cada pessoa/navegador tem a sua base. Barra azul no topo: trocar usuário de teste (Administrador dono, Gestor, Operador, Consulta, + novos), **Exportar JSON** (backup), **Importar JSON** (substituir ou mesclar) e **Limpar**.
- **Dados iniciais:** arquivo JSON entregue fora do repositório (municípios e parcelamentos), carregado por *Importar JSON*. **Nunca** coloque dados reais no repositório: o Pages publica os arquivos da branch.
- **Perfis e senhas** funcionam como na versão Claude, mas sem controle de acesso real (qualquer pessoa troca de usuário na barra) — uso apenas para testes.
- **Fora do Claude** (`*.github.io`, `file://`, `localhost`) o `index.html` da raiz carrega `local/local-shim.js` automaticamente — funciona com o Pages publicando a branch `main` (raiz). Dentro do Claude nada muda.
- **GitHub Pages:** alternativamente, o workflow `.github/workflows/pages.yml` gera o build em todo push para `main`/`homologacao` e publica a partir de `main`. Ative uma vez em *Settings → Pages → Build and deployment → Source: GitHub Actions*. Atenção: em repositório privado o Pages exige plano pago, e o site publicado fica acessível a quem tiver o endereço (o código é público, os dados não — continuam no navegador).

## Aba CIP

Criar competência coleta da aba IP (por município, somando as linhas): encontro de contas, VLR ARR, PDA, VALOR TOTAL IP e SALDO (exibido como SALDO ESPERADO). A competência precisa existir em IP. **Atualizar competência** compara a CIP com o IP atual e lista municípios novos ou alterados; ao confirmar, mantém os valores depositados. Coluna DEPOSITADO é digitada; o botão **=** preenche com o saldo esperado; DIFERENÇA = depositado − saldo esperado.

- **IP · Novo registro:** inclusão manual com validação (competência AAAACC, município da lista, conta contrato, valores numéricos, conta duplicada no mesmo município/competência). O registro é acrescentado e marcado como inclusão manual.
- **CIP:** valores negativos em vermelho; linhas com saldo negativo não têm o botão `=`.
