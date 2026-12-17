# ColumGo — contexto do projecto

Aplicação de secretária para gestão de pombos-correio, em Go: interface Fyne
(`cmd/columgo`), núcleo puro (`internal/core`), documentos (`internal/doc`) e
uma CLI sem janela (`cmd/columgo-cli`). Vive em `/home/nasp/Code/ColumGo`.

## Builds e artefactos

- **A CI é o portão, não um espelho.** O workflow `build.yml` tem um job
  `test` (formatação, `go vet`, testes, guardas de arquitectura, cabeçalhos e
  links) e os jobs de build (`windows`, `linux-arm64`) têm `needs: test`.
  **Teste vermelho = zero builds e zero artefactos.**
- Compilações locais servem só para iterar (`go build ./...`, `go test ./...`).
  Não se guardam artefactos no repositório nem se mantêm pastas de build
  antigas: `dist/` está no `.gitignore`.
- **Os binários de uso vivem só em `~/Code/Apps`.** `scripts/fetch-apps.sh`
  descarrega o último run verde da CI e instala-o por cima do anterior; é o
  único caminho para obter executáveis nesta máquina. Nunca se acumulam
  versões nem se guardam cópias no repositório, em `~/Code/fpwork` ou em
  `/tmp`.
- **Windows é um `.exe` só para clicar**: `dist/ColumGo.exe`, sem DLL ao lado,
  sem consola, com ícone. O recurso (`cmd/columgo/rsrc_windows_amd64.syso`) é
  gerado por `scripts/gen-windows-res.sh` e está commitado; a CI falha se o
  executável passar a importar `libgcc`, `libwinpthread` ou `libstdc++`.
- Sem PRs nem releases, salvo pedido explícito.

## Regras do projecto

- Licença MIT. Um único executável portátil por plataforma: sem instalador,
  sem administrador, sem registo, sem serviços e sem conta.
- Alvos: `windows/amd64` e `linux/arm64` — Raspberry Pi 4 e Raspberry Pi 5
  usam o mesmo build (sistema de 64 bits).
- Arquitectura: `internal/core` é domínio puro (sem I/O, sem `database/sql`,
  sem `fyne`); `internal/doc` produz o modelo de layout e o PDF sem UI;
  `internal/ui` é a única camada que importa `fyne.io`. O acesso ao sistema
  operativo fica em `internal/platform`.
- `cgo` só existe em `cmd/columgo` e `internal/ui`. Núcleo, base de dados,
  documentos e CLI compilam com `CGO_ENABLED=0`.
- Interface em português de Portugal por omissão, com opção de inglês. Nenhuma
  string visível é escrita no código: todas vêm do catálogo i18n
  (`assets/i18n/*.json`).
- Documentos: o layout é um modelo em milímetros; o PDF é A4 (595×842 pt) com
  fontes embutidas. O mesmo modelo alimenta a pré-visualização e a impressão.
- **Sem referências a produtos comerciais** na árvore, nos comentários, nos
  commits ou no CHANGELOG. Não se comparam funcionalidades nem se copiam
  interfaces, textos, imagens ou marcas.
- O `PLANO.md` é local e **não vai para o remoto** (está no `.gitignore`).
- **Commit e push em cada actualização.** No fim de cada lote: `git add -A`,
  commit com descrição funcional, `git push`, e acompanhar a run da CI.

## Testes nativos (obrigatório)

- Cada implementação entra com testes no mesmo lote. Nada de "testar depois".
- **Mínimo de 3 variações por implementação**: caso típico, caso-limite
  (vazio, n=1, valor extremo, empate) e entrada inválida ou degenerada. Num
  cálculo (COI, velocidade, classificação), uma das variações compara com o
  valor de referência.
- Bug corrigido ⇒ teste de regressão que falha antes e passa depois.
- Um teste que só verifica "não faz panic" não conta.
- A CI corre `go test ./...`; os testes usam ficheiros temporários e não
  dependem de rede nem de dados pessoais.

## Menus e opções (obrigatório)

- Cada item de menu e cada opção tem lógica implementada e testada a 100 %.
  Não há entradas desactivadas, placeholders ou "em breve".
- Uma opção que ainda não pode ser validada fica de fora da interface até o
  ser; não se acrescenta primeiro e valida depois.
- Uma entrada morta remove-se.

## Documentos A4 (portão de qualidade)

- O PDF do pedigree tem de medir 595×842 pt, abrir sem avisos e imprimir em
  A4 numa folha, no Windows e no Pi.
- Acentos portugueses (`ç ã õ á é í ó ú â ê ô à`) têm de sair corretos; há um
  teste de cobertura de glifos sobre as fontes embutidas.
- O mesmo template produz o mesmo documento nas duas plataformas (comparação
  por estrutura de texto, não por bytes).
- A referência visual do documento não se publica: contém dados pessoais.

## Dependências

- Só entram com justificação escrita em `docs/DECISIONS.md`: licença
  permissiva, manutenção, cgo e tamanho.
- `go mod vendor` não é usado: as versões ficam fixas em `go.mod`/`go.sum` e a
  CI descarrega e verifica os hashes. O repositório não carrega dependências.

## Guardas automáticos

- `go vet ./...`, `gofmt -l .` vazio, `go test ./...`.
- `scripts/check-architecture.py` — regras de camadas.
- `scripts/check-headers.py` — SPDX em todos os `.go`.
- `scripts/check-links.py` — ligações relativas nos documentos.
- `scripts/check-neutral.py` — vocabulário neutro; a lista de termos privados
  fica num ficheiro local que não é publicado.

## Pull requests (rule)

- Never open a pull request unless the owner (Nuno) explicitly asks. Close the work with commit + push directly to `main` (`gh pr create` is blocked by the guard without `TAREFAS_PR_OK=1`).

## Commit attribution (rule)

- Never add `Co-authored-by` / `Signed-off-by` / "Generated with ..." AI credit lines to commit messages — the owner does not want AI listed as contributor.
