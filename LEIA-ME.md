# LEIA-ME — ColumGo para Windows

O pacote contém `ColumGo.exe` (janela) e `columgo-cli.exe` (linha de comandos).
Não há instalador, registo, serviço, conta nem ligação à Internet. Pode copiar
os ficheiros para qualquer pasta e executá-los a partir daí.

## Arranque sem administrador

Faça duplo clique em `ColumGo.exe`. Não é pedida elevação de privilégios e não
aparece uma consola: o programa abre diretamente a janela. Para usar a linha de
comandos, abra uma consola na pasta do pacote e execute
`columgo-cli.exe --help`.

## Diretório de dados

Sem configuração, os dados ficam em `%LOCALAPPDATA%\ColumGo` da sua conta.
Aí são criadas as pastas `database/` (SQLite), `media/`, `exports/`,
`backups/` e `logs/`. A base de dados nunca é copiada enquanto está aberta.
Para transportar tudo, copie essa pasta com a aplicação fechada.

## Modo portátil

Crie um ficheiro vazio chamado `columgo.portable` ao lado de `ColumGo.exe`.
A partir daí, a aplicação passa a guardar os dados em `ColumGoData/` na mesma
pasta do executável. Assim, o pacote e os dados viajam juntos num disco USB.
Retire o ficheiro para voltar ao diretório `%LOCALAPPDATA%\ColumGo`.

## Backup e restauro

Em **Definições**, use **Backup** para escrever uma cópia consistente da base
de dados e dos anexos. Na linha de comandos, os equivalentes são
`columgo-cli backup <destino>` e `columgo-cli restore <ficheiro>`. O restauro
escreve primeiro numa pasta nova e nunca substitui dados existentes sem
confirmação. Guarde uma cópia fora do computador.

## Impressão A4

Os documentos são gerados em A4 (595 × 842 pt) com fontes incorporadas. Na
**Genealogia** use **Guardar PDF** ou **Imprimir**; nos **Concursos** use
**Gerar relatório**. O ficheiro fica em `exports/`. Imprima a 100 % de escala,
sem ajustar à página, para respeitar as margens do documento.
