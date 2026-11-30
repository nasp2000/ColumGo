# T49 — Levantamento de gaps face ao pedido

Data: 2026-11-30  
Repo: `/home/nasp/Code/ColumGo`  
Base: `HEAD = origin/main = 8b276953ff1271640a5440286df57581bbe8f927`; CI `46310557519` verde nos três jobs.  
Âmbito deste item: **documento apenas**. Não se altera código de funcionalidade, não se cria tag nem release.

## Como ler a tabela

- **Existe** — funcionalidade completa e verificável no repositório.
- **Parcial** — há parte da funcionalidade (modelo, dados, CLI ou lógica), mas falta a integração que o pedido descreve.
- **Em falta** — não existe implementação no repositório.

O pedido diz "9 itens" mas enumera dez expressões. As duas expressões de distribuição — "builds Win64+RPi portáteis" e "dados ao lado do exe" — são tratadas como um único item (n.º 7), por serem o mesmo eixo; ficam assim nove linhas e nenhuma expressão fica por classificar.

## 1. Tabela de gaps

| # | Item pedido | Estado | Prova no código (ficheiro:linha) | Lacuna |
|---|---|---|---|---|
| 1 | Leveza em máquina de 4 GB | **Parcial** | `PLANO.md:504-510` fixa arranque `< 2 s` no Pi 4 e memória `< 300 MB`; `docs/ROADMAP.md:14` e `PLANO.md:525-526,622` pedem medir tamanho/arranque/OpenGL/memória; `docs/DECISIONS.md:13-33,57-61` justifica Fyne (cgo+OpenGL), SQLite e PDF puro Go; `go.mod:5-11,13-59` (5 dependências diretas, 46 indiretas); `assets/embed.go:18-19` incorpora fontes/templates; `.github/workflows/build.yml:126-130,171-175` reduz binário com `-ldflags "-s -w"`. | Há orçamento nominal, mas **nenhuma medição, script ou relatório** de RAM/arranque nos alvos; a expressão "4 GB" não ocorre em nenhum ficheiro do repositório. Não há `testing.B`, `runtime.ReadMemStats` nem limite aceite publicado. |
| 2 | Tema claro | **Parcial** | `cmd/columgo/main.go:230-240` aplica `theme.LightTheme()`/`DarkTheme()`; `:246-250` mostra o seletor em Definições; `:34-35,48-51` persistem apenas o idioma; `assets/i18n/pt-PT.json:44-46` e `assets/i18n/en.json:44-46` têm "Tema/Claro/Escuro"; `docs/USER_GUIDE.md:67-70`. | O default é o **tema do sistema** (a aplicação nunca chama `SetTheme` no arranque, `cmd/columgo/main.go:28-56`) e a escolha **não sobrevive ao reinício**. Sem teste de preferência (`cmd/columgo/main_test.go:17-40` cobre só as tabs). |
| 3 | Menu de amostras | **Parcial** | `internal/demo/demo.go:19-31,33-60,62-65` gera pombos, árvore e contactos sintéticos; `cmd/columgo/main.go:88-89,141-160` mostra esses dados fixos nas tabs; `cmd/columgo-cli/main.go:116,131-140,160-162` tem `pdf --demo`; `assets/i18n/pt-PT.json:4-9` só tem chaves de navegação das cinco tabs. | As amostras são **decoração estática**, não uma ação: não há item de menu, nem carregamento para a base de dados, nem chaves i18n de amostras. `internal/ui` não contém qualquer ocorrência de sample/demo/exemplo. |
| 4 | Fotos por anilha com redimensionamento | **Parcial** | `internal/store/migrations/0001_init.sql:31-42,44-52,71` (anexos, anilha, `pigeon.photo_id`); `internal/store/migrations/0002_entities.sql:8` e `0003_attachments.sql:6-20` (índice da anilha e integridade do link); `internal/store/attachment.go:48-60,127-205,255-320` guarda os **bytes originais** com SHA-256; `internal/store/pigeon.go:232-253` (`GetPigeonByRing`); `cmd/columgo-cli/main.go:691-779` (`pombos show` mostra a foto); `docs/DATA_MODEL.md:40-42`. | O anexo existe e é localizável pela anilha, mas **não há decoding, dimensões, DPI nem qualidade** — só um limite de 20 MB (`internal/store/attachment.go:24-25,139-144`). `go.mod:40` tem `nfnt/resize` apenas como indireto e nenhum `.go` o importa. A GUI não tem importação de foto (o único `dialog.NewFileOpen` é para CSV em `internal/ui/races.go:631-646`) e o PDF não recebe a imagem (`cmd/columgo-cli/pombos_pedigree.go:38-41`, `internal/doc/render.go:152-156`), apesar da meta em `PLANO.md:338-339`. |
| 5 | Árvore genealógica | **Parcial** | `internal/core/coi/coi.go:3-12,29-44,57-80`; `internal/store/pedigree_tree.go:12-22,24-67,69-113,115-153` (3–6 gerações, ascendentes/descendentes); `cmd/columgo-cli/main.go:929-1014` (`arvore --geracoes --direcao`); `internal/doc/pedigree.go:12-28,404-408` e `internal/doc/preview.go:5-39` (árvore no PDF e outline); `cmd/columgo-cli/pombos_pedigree.go:29-67`. | A lógica, a CLI e o documento estão completos, mas **a GUI não tem visualização interativa**: o separador Genealogia usa `demo.Tree()` (`cmd/columgo/main.go:141-160`). Não existe qualquer widget de árvore na interface. |
| 6 | Contactos | **Parcial** | `internal/store/migrations/0001_init.sql:20-29` (tabela `contact`) e `0002_entities.sql:2-6`; `internal/store/loft.go:134-240` (modelo, `AddContact`, `GetContact`, `AllContacts`, `Contacts`); `cmd/columgo-cli/main.go:1358-1466` (`contactos list` e `contactos add`); `assets/i18n/pt-PT.json:177-203`; `docs/USER_GUIDE.md:129-134`. | **Sem ecrã na GUI** e sem edição/apagamento em lado nenhum (a store só tem `AddContact`). Além disso, o rodapé do pedigree procura contactos com entidade `pigeon` (`cmd/columgo-cli/pombos_pedigree.go:69-89`) enquanto a CLI grava entidade `loft` (`cmd/columgo-cli/main.go:1449-1456`), pelo que os contactos registados não chegam ao PDF. |
| 7 | Builds Win64 + RPi portáteis e dados ao lado do exe | **Existe** (builds) / **Parcial** (dados) | `AGENTS.md:29-32` define um executável portátil por alvo; `.github/workflows/build.yml:102-146` (Windows amd64, `.exe` GUI, zip verificado e artefacto `ColumGo-windows-amd64`) e `:148-223` (Linux arm64, binários e `.deb`); `scripts/package-windows.py:21-31,101-125,165-180` (manifesto, subsistema GUI, recursos e DLLs proibidas); `scripts/package-deb.py:28-35` fixa `arm64`. `internal/platform/platform.go:15-17,20-42,86-95` implementa `columgo.portable`: com o marcador ao lado do exe, os dados ficam em `<exe>/ColumGoData`; sem ele, `%LOCALAPPDATA%`/XDG (`docs/USER_GUIDE.md:13-24`, `LEIA-ME.md:14-26`). | Os builds e os pacotes estão fechados e verdes. O modo "dados ao lado do exe" é **opt-in e manual**: é preciso criar o ficheiro marcador; por omissão os dados ficam no diretório por utilizador. |
| 8 | Panfleto A4 | **Em falta** | `internal/doc/template.go:11-13,34-57` valida apenas templates A4 de pedigree de 3–6 gerações; `assets/embed.go:18-19,39-54` incorpora e enumera `templates/*.json`, existindo só `assets/templates/pedigree-3.json:1-10` e `pedigree-4.json:1-10`; `cmd/columgo-cli/main.go:112-123,145-168,184-200` gera PDF só a partir desses templates; `internal/store/document.go:16-17` regista apenas pedigree. | Não existe template de panfleto, modelo de documento, composição, renderer, comando CLI nem entrada na GUI. A condição `status.flyer` em `assets/i18n/pt-PT.json:30` é um estado de pombo, não um documento. |
| 9 | MCP | **Em falta** | Busca em texto rastreado: nenhum pacote, ficheiro, dependência em `go.mod` nem handler contém MCP, "model context" ou JSON-RPC. Os únicos resultados são falsos positivos: `internal/doc/pedigree_golden_test.go:360,368` (`model.Context`, tipo do analisador de PDF) e `scripts/package-deb.py:35` (`libxdmcp6`, dependência Debian). | Falta a camada inteira: servidor, registo de ferramentas, handler JSON-RPC e integração cliente. Não há superfície headless documentada para a expor. |

## 2. Achado transversal

A aplicação de secretária é hoje uma **casca de demonstração**, enquanto a funcionalidade real vive na CLI e nas camadas `core`/`store`/`service`:

- `cmd/columgo/main.go:61-67` — exatamente cinco separadores; `cmd/columgo/main_test.go:37-39` só conta os separadores.
- `cmd/columgo/main.go:88-89,123,133-134` — a tabela de pombos usa `demo.Pigeons()` e o campo de pesquisa não tem handler.
- `cmd/columgo/main.go:141-160` — Genealogia usa `demo.Tree()` e `demo.Contacts()`.
- `cmd/columgo/main.go:80-83` — cartões com valores fixos (`"128"`, `"34"`, `"5"`, `"—"`).
- `assets/i18n/pt-PT.json:48` / `en.json:48` — `settings.backup` está no catálogo mas não é renderizado (`cmd/columgo/main.go:246-250`), apesar da promessa em `LEIA-ME.md:30-31`.

Isto corrobora os estados "parcial" dos itens 2, 3, 5 e 6: **não basta a lógica headless** — os itens só fecham quando a GUI usar dados reais e não tiver controlos inertes, conforme `AGENTS.md:63-69`.

## 3. Plano por fases

### Fase 1 — Fundação da GUI e orçamento de leveza **(primeiro incremento proposto)**

Porquê primeiro: é o bloco mais pequeno que estabelece o portão não funcional (memória/arranque) antes de se juntarem funcionalidades, e transforma a casca de demonstração numa base testável da qual os itens 3, 5 e 6 dependem.

Âmbito:
1. Medir arranque e memória em Windows amd64 e linux/arm64 com script reproduzível e registar o resultado em `docs/`; fixar o limite aceite (`< 300 MB`, `PLANO.md:509`) como critério de regressão.
2. Tema claro como default e preferência persistida em `cmd/columgo/main.go` (junto do idioma, `:34-35`), com teste de arranque/seleção.
3. Item de menu "Amostras" que carrega `internal/demo` para a base de dados real, substituindo os valores fixos das tabs e removendo os controlos inertes apontados na secção 2; chaves novas nos dois catálogos i18n.

Critério de saída: medição publicada, tema sobrevive ao reinício, amostras são uma ação com estado real, nenhuma entrada morta, testes de caso típico/limite/inválido e CI verde nos três jobs.

### Fase 2 — Contactos e árvore com dados reais

Fechar o item 6 de ponta a ponta (`UpdateContact`/`DeleteContact` na store, CLI `edit`/`remove`, ecrã na GUI, correção do rodapé do pedigree para a entidade `loft`) e ligar o item 5 ao `internal/store/pedigree_tree.go` com uma visualização interativa de 3–6 gerações. Depende da Fase 1 para o menu e para a ligação da GUI à base de dados.

### Fase 3 — Fotos por anilha com redimensionamento

Levar o item 4 ao estado completo: redimensionamento no núcleo (dimensão alvo e 200–300 dpi, `PLANO.md:338-339`), redução do peso em bytes, importação por anilha na GUI/CLI, e ligação do anexo a `doc.Individual.Photo` no PDF. Testes com valor de referência de dimensões e com entrada inválida (ficheiro não imagem, ficheiro demasiado grande).

### Fase 4 — Panfleto A4

Item 8: novo template declarativo, tipo de documento no `internal/doc`, registo na store, seleção na CLI e entrada na GUI; golden test do IR e validação do PDF A4 nos dois alvos. Reutiliza o motor de documentos existente, sem nova dependência.

### Fase 5 — MCP

Item 9: servidor headless sobre a camada `service`, com registo explícito de ferramentas, handler JSON-RPC e testes de caso típico, limite e entrada inválida. Fica por último porque depende da estabilidade das operações de leitura/escrita fechadas nas fases anteriores (contactos, fotos, árvore, documentos).

### Fase 6 — Distribuição final

Rever o item 7: tornar o modo "dados ao lado do exe" explícito no guia e considerar torná-lo automático sem quebrar instalações existentes; validar novamente os três jobs de CI e os pacotes Win64/arm64 após as fases anteriores.

## 4. Notas de processo

- `PLANO.md` é local e não publicado; é citado aqui apenas como texto, sem ligação.
- Nenhum dado pessoal real foi usado neste levantamento — todas as provas são caminhos de código, nomes de funções e metas documentadas.
- O ficheiro não versionado `oc_t49_start_free.log` é um transcript da sessão; fica fora do commit deste documento.
