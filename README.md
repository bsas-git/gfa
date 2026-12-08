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
| **Configurações** | Acesso e perfis · colunas de impressão (IP e PP) · lista de municípios. |
| **Auditagem** | Só Administrador: sessões (acesso, saída, erros de senha) e alterações de dados (valor antigo × novo). |

## Regras de cálculo

- **Total PP** = total faturas + Σ(valor corrigido − valor atual) das correções + parcelamentos de PRÉDIOS ativos na competência + outros débitos − outros créditos.
- Parcelamento ativo na competência: situação ATIVO e `início ≤ competência ≤ fim`.
- COMPETENCIA no formato `AAAACC` (ano + ciclo), ex.: `202609`.
- PARCEIRO NEGOCIO casa com COD_PARC da lista de municípios (zeros à esquerda ignorados).

## Perfis

| Perfil | Permissões |
|---|---|
| Consulta | visualiza, exporta, imprime |
| Operador | + importa IP, edita PP, cadastra parcelamentos, correções e créditos/débitos |
| Gestor | + encerra parcelamentos |
| Administrador | + municípios, perfis, colunas de impressão, exclusão de competências, redefinição de senhas, Auditagem |

O dono do artefato é sempre Administrador.

## Arquivos

- `index.html` — a aplicação inteira (HTML, CSS e JS).
- `capabilities.json` — declaração de capacidades do artefato (banco, usuário, downloads) com as regras de acesso.
- `docs/DADOS.md` — estrutura das coleções no banco do artefato.

## Como publicar uma alteração

1. Edite `index.html` e faça commit aqui.
2. Publique o mesmo arquivo no artefato (slug `1d85015e-5a7f-4fda-bea9-896dd2141956`).
3. Se mudar regras de acesso, atualize `capabilities.json` e declare-as no artefato.
