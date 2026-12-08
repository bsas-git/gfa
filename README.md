# GFA — Gestão de informações de arrecadação e faturamento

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
| **Correções** | Competência, município, UC/CC, valor atual, valor corrigido (opcional), comentários com data/hora. |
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
