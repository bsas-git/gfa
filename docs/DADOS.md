# Estrutura de dados (banco do artefato)

Documentos JSON por caminho. Valores monetários em número (reais).

| Caminho | Conteúdo |
|---|---|
| `config/municipios` | `{items:[{cod, municipio, cigip:"SIM"/"NÃO" (exibido como Ativo), reg, enc}]}` |
| `config/impressao` | `{ip:[colunas], pr:[colunas]}` — colunas impressas em IP e PP |
| `ip/{AAAACC}` | `{comp, rows:[…linha da planilha normalizada…], arquivo, em, por}` |
| `pp_comps/{AAAACC}` | competência aberta em PP: `{comp, criadoEm, criadoPor, municipios, parcelamentos, valorParcelamentos}` |
| `predios/{AAAACC}_{cod}` | `{comp, cod, faturas, debitos*, creditos*, obs*, parcelamentos, parcInfo, em, por}` (*legado, não usados) |
| `parcelamentos/{id}` | `{id, cod, municipio, tipo:"ILUMINAÇÃO"/"PRÉDIOS", termo, entrada, parcelas, valor, ini:"MM/AAAA", fim, part, status:"ATIVO"/"ENCERRADO", obs, encEm, encPor, encMotivo, …}` |
| `correcoes/{id}` | `{id, comp, cod, municipio, uc, valorAtual, valorCorrigido|null, criadoEm, criadoPor, atualizadoEm, atualizadoPor}` |
| `comentarios/{id}` | `{id, corrId, texto, em, por}` |
| `lancamentos/{id}` | `{id, comp, cod, municipio, tipo:"CRÉDITO"/"DÉBITO", valor, motivo, criadoEm, criadoPor, …}` |
| `perfis/{userId}` | `{uid, perfil:"consulta"|"operador"|"gestor"|"administrador"}` |
| `senhas/{userId}` | `{uid, salt, hash}` — PBKDF2-SHA256, 150 mil iterações |
| `auditoria/{userId}` | marcador `{uid, ultimo}` |
| `auditoria/{userId}/ev/{dia}-{sessão}-{parte}` | `{events:[{tipo:"sessao"|"dados", evento|aba/acao/ref/antigo/novo, uid, perfil, em, sess, disp}]}` |

IDs de usuário são opacos (vindos da plataforma); nomes são resolvidos na exibição.

- `cip_comps/{comp}`: {comp, criadoEm, criadoPor, municipios, saldo, atualizadoEm?, atualizadoPor?}
- `cip/{comp}_{cod}`: {comp, cod, nome, encontro, vlrArr, pda, valorTotalIp, saldo, depositado (número ou null), em, por} — snapshot da aba IP, somado por município.
