# Ambientes publicados

| Ambiente | Ramo | Artefato | Slug |
|---|---|---|---|
| Produção | `main` | https://claude.ai/artifact/4eRTHsWZz4uGYKUwodC4dB | `1d85015e-5a7f-4fda-bea9-896dd2141956` |
| Homologação | `homologacao` | https://claude.ai/artifact/682sroqqVbrXxRzKPB1PGU | `29790e6d-4cc0-4912-a7d7-ce86d741f7f9` |

Para publicar em homologação, troque `content="producao"` por `content="homologacao"` na
`<meta name="gfa-ambiente">` do `index.html` no momento da publicação (o arquivo no repositório
fica sempre com `producao`).

Homologação foi iniciada com a mesma lista de municípios e os mesmos parcelamentos de produção;
os demais dados (IP, PP, correções, créditos/débitos, perfis, auditoria) são independentes.

## Local / GitHub Pages

- Build: `bash local/build.sh` → `dist/index.html` (ambiente `local`, badge LOCAL e barra azul).
- Publicação: GitHub Actions → GitHub Pages a partir de `main` (endereço esperado: https://bsas-git.github.io/gfa/).
- Persistência: `localStorage` do navegador; sem dados compartilhados entre usuários.
