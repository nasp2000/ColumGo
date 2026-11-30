# T49 — Levantamento de gaps face ao pedido

Data: 2026-11-30  
Repo: `/home/nasp/Code/ColumGo`  
- Base do levantamento: `HEAD = origin/main = 8b276953ff1271640a5440286df57581bbe8f927`; CI `46310557519` verde nos três jobs.
- Base da Fase 3: Fase 2 fechada em `ae28bb1c23990b3a5e2fac483d5a0c23d911a027`; CI `46432972028` verde nos quatro jobs.
- Base da Fase 4: Fase 3 fechada em `ea7d9422ec85b2aec1afcd1358e8ca77817907a6`; CI `46437491751` verde nos quatro jobs.
- Base da Fase 6: Fase 5 fechada em `d7634352a286d5409d48929cec2bdf90086d26e0`; CI `46449581125` verde nos quatro jobs.
Âmbito do levantamento original: **documento apenas**, sem alterar funcionalidade. Na Fase 6 altera-se apenas o empacotamento e a documentação de distribuição; não se cria tag nem release.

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
| 4 | Fotos por anilha com redimensionamento | **Existe** | `internal/core/photo/photo.go` (`TargetSide`, `PixelsForPrintWidth`, `EffectiveDPI`, `Resize`); `internal/core/photo/testdata/dimensions.json` (golden de dimensões); `internal/service/photo.go` (`ImportPigeonPhoto`, `PhotoImage`); `cmd/columgo/views.go` (`choosePhoto`, `importPhoto`); `cmd/columgo-cli/pombos_foto.go` (`pombos foto`); `internal/service/desktop.go` e `cmd/columgo-cli/pombos_pedigree.go` (`Photo:` no `doc.Individual`); `internal/doc/pedigree.go` (`placeTree`) e `internal/doc/render.go` (`drawImage`). | Sem lacuna nesta fase: importação por anilha na GUI e na CLI, alvo de 219 px (214–299 dpi nas caixas de 26–18,625 mm), compressão JPEG, ficheiro não-imagem e acima de 20 MB rejeitados, e foto incluída no PDF A4. |
| 5 | Árvore genealógica | **Parcial** | `internal/core/coi/coi.go:3-12,29-44,57-80`; `internal/store/pedigree_tree.go:12-22,24-67,69-113,115-153` (3–6 gerações, ascendentes/descendentes); `cmd/columgo-cli/main.go:929-1014` (`arvore --geracoes --direcao`); `internal/doc/pedigree.go:12-28,404-408` e `internal/doc/preview.go:5-39` (árvore no PDF e outline); `cmd/columgo-cli/pombos_pedigree.go:29-67`. | A lógica, a CLI e o documento estão completos, mas **a GUI não tem visualização interativa**: o separador Genealogia usa `demo.Tree()` (`cmd/columgo/main.go:141-160`). Não existe qualquer widget de árvore na interface. |
| 6 | Contactos | **Parcial** | `internal/store/migrations/0001_init.sql:20-29` (tabela `contact`) e `0002_entities.sql:2-6`; `internal/store/loft.go:134-240` (modelo, `AddContact`, `GetContact`, `AllContacts`, `Contacts`); `cmd/columgo-cli/main.go:1358-1466` (`contactos list` e `contactos add`); `assets/i18n/pt-PT.json:177-203`; `docs/USER_GUIDE.md:129-134`. | **Sem ecrã na GUI** e sem edição/apagamento em lado nenhum (a store só tem `AddContact`). Além disso, o rodapé do pedigree procura contactos com entidade `pigeon` (`cmd/columgo-cli/pombos_pedigree.go:69-89`) enquanto a CLI grava entidade `loft` (`cmd/columgo-cli/main.go:1449-1456`), pelo que os contactos registados não chegam ao PDF. |
| 7 | Builds Win64 + RPi portáteis e dados ao lado do exe | **Existe** | `AGENTS.md:29-32` define um executável portátil por alvo; `.github/workflows/build.yml:135-151` (zip win64 com marcador, verificação GUI/imports e artefacto `ColumGo-windows-amd64`) e `:187-207,242-246` (zip arm64 com marcador, smoke em casa limpa e artefacto `ColumGo-linux-arm64-zip`); `scripts/package-portable.py:23,37-49,58-73,194-251,263-311` (manifesto fixo, marcador vazio, arranque limpo e `ColumGoData/exports`); `internal/platform/platform.go:15-17,22-54,98-108` e `internal/platform/platform_test.go` (com o marcador ao lado do exe, os dados ficam em `<exe>/ColumGoData` nos dois alvos; sem ele, `%LOCALAPPDATA%`/XDG). | Sem lacuna nesta fase: os dois zips são portáteis por omissão, sem instalação, administrador ou registo; a pasta de dados é criada ao lado do executável no primeiro arranque (smoke real no arm64, contrato de pacote e testes de `DataDir` no Windows). O `.deb` arm64 permanece como opção separada. |
| 8 | Panfleto A4 | **Existe** | `assets/templates/flyer-a4.json` (template declarativo com `kind: flyer`); `internal/doc/flyer.go` (`FlyerStyle`, `FlyerInput`, `Flyer`); `internal/doc/template.go` (`Kind`, `KindFlyer`, validação por tipo); `internal/doc/testdata/flyer-ir.json` (golden do IR); `internal/service/flyer.go` (`FlyerData`, `FlyerPDF`, `FlyerPDFFor`); `internal/store/document.go` (`DocumentFlyer`); `cmd/columgo-cli/pombos_flyer.go` (`pombos flyer`); `cmd/columgo/flyer_view.go` (separador Panfleto). | Sem lacuna nesta fase: foto no canto superior esquerdo, contactos menores no canto inferior direito, A4 validado com analisador independente nos testes e nos dois alvos de build, sem nova dependência. |
| 9 | MCP | **Existe** | `internal/mcp/registry.go` (registo explícito de ferramentas com esquema), `internal/mcp/server.go` (handler JSON-RPC 2.0 e transporte stdio), `internal/mcp/tools.go` (13 ferramentas sobre `internal/service`), `cmd/columgo-mcp/main.go` (servidor headless), `internal/service/documents.go` (geração e registo de PDFs) e `internal/mcp/*_test.go` (casos típico, limite e inválido). | Sem lacuna nesta fase: qualquer cliente fala JSON-RPC 2.0 padrão sobre stdio; não há cliente empacotado nem alteração aos builds/packaging da fase 6. |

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

### Fase 3 — Fotos por anilha com redimensionamento **(concluída)**

Levar o item 4 ao estado completo: redimensionamento no núcleo (dimensão alvo e 200–300 dpi, `PLANO.md:338-339`), redução do peso em bytes, importação por anilha na GUI/CLI, e ligação do anexo a `doc.Individual.Photo` no PDF. Testes com valor de referência de dimensões e com entrada inválida (ficheiro não imagem, ficheiro demasiado grande).

Fecho: `internal/core/photo` calcula o lado alvo de 219 px a partir da caixa impressa e redimensiona com amostragem de área sem nova dependência; `internal/service/photo.go` decodifica, achata sobre branco, comprime em JPEG e liga o anexo por anilha, devolvendo contagens de bytes antes/depois. A GUI tem o botão *Importar foto* no separador de pedigree e a CLI tem `pombos foto`; ambos usam o mesmo serviço. `PhotoImage` converte a imagem para RGBA de 8 bits antes de a entregar ao renderizador, evitando o PNG de 16 bits que o leitor de imagens do PDF rejeita. Os dois construtores de árvore preenchem `doc.Individual.Photo`, pelo que sujeito e ascendentes com foto aparecem no PDF. Golden de dimensões no núcleo e testes de caso típico, limite (1×1, PNG e JPEG) e inválido (não-imagem, > 20 MB, anilha desconhecida) na GUI, na CLI e no serviço; o PDF com foto é A4, tem XObject de imagem com `/Width` e `/Height` iguais ao alvo e fica abaixo de 2 MB.

### Fase 4 — Panfleto A4 **(concluída)**

Item 8: novo template declarativo, tipo de documento no `internal/doc`, registo na store, seleção na CLI e entrada na GUI; golden test do IR e validação do PDF A4 nos dois alvos. Reutiliza o motor de documentos existente, sem nova dependência.

Fecho: `assets/templates/flyer-a4.json` declare o tipo `flyer` e a geometria; `internal/doc/template.go` distingue `KindPedigree` de `KindFlyer` sem quebrar os templates antigos, e `internal/doc/flyer.go` compõe a foto no canto superior esquerdo com os contactos num bloco menor no canto inferior direito. `internal/service/flyer.go` junta pombo, pombal e contactos reais e renderiza com o motor existente, sem nova dependência. A store aceita `DocumentFlyer`, a CLI tem `pombos flyer --anilha ... [--template ID] [--preview|--print] [--db caminho]` e a GUI tem o separador Panfleto; ambos registam o PDF. O golden do IR (`testdata/flyer-ir.json`) fixa posições, fontes e textos sem incluir pixéis, e os testes de CLI e GUI validam uma única página A4 de 595 × 842 pt com `pdfcpu` e asserção literal do `MediaBox`, nos dois alvos de build. Casos típico, limite (sem foto, sem contactos, sem parâmetros) e inválido (template ausente, de pedigree ou com travessia de caminho, anilha desconhecida) estão cobertos.

### Fase 5 — MCP **(concluída)**

Item 9: servidor headless sobre a camada `service`, com registo explícito de ferramentas, handler JSON-RPC e testes de caso típico, limite e entrada inválida. Fica por último porque depende da estabilidade das operações de leitura/escrita fechadas nas fases anteriores (contactos, fotos, árvore, documentos).

Fecho: `internal/mcp` regista explicitamente treze ferramentas com esquema de entrada e descrições do catálogo i18n, e responde `initialize`, `ping`, `tools/list` e `tools/call` em JSON-RPC 2.0, incluindo lotes e notificações. O transporte é stdio, sem dependências novas e sem `fyne`: o guarda de arquitetura passa a proibir a importação da toolkit tanto em `internal/mcp` como em `cmd/columgo-mcp`. As ferramentas cobrem os contadores e amostras da Fase 1, contactos e árvore da Fase 2, importação de fotos da Fase 3 e geração/listagem de pedigree e panfleto A4 da Fase 4; todas delegam em `internal/service`, incluindo as novas operações de documentos. Erros de validação da store e de template chegam ao cliente como conteúdo `isError` com texto traduzido; erros de protocolo usam os códigos padrão. Os testes cobrem caso típico, limite (base vazia, valores por omissão, imagem 1×1, lote sem resposta) e inválido (JSON partido, método e ferramenta desconhecidos, argumentos em falta ou com tipo errado, template do tipo oposto, anilha desconhecida), e confirmam que os dois PDFs gerados são A4. Builds e packaging não foram alterados nesta fase.

### Fase 6 — Distribuição final

Rever o item 7: tornar o modo "dados ao lado do exe" explícito no guia e considerar torná-lo automático sem quebrar instalações existentes; validar novamente os três jobs de CI e os pacotes Win64/arm64 após as fases anteriores.

## 4. Notas de processo

- `PLANO.md` é local e não publicado; é citado aqui apenas como texto, sem ligação.
- Nenhum dado pessoal real foi usado neste levantamento — todas as provas são caminhos de código, nomes de funções e metas documentadas.
- O ficheiro não versionado `oc_t49_start_free.log` é um transcript da sessão; fica fora do commit deste documento.
