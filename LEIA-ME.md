# LEIA-ME — ColumGo portátil

O pacote contém a janela (`ColumGo.exe` no Windows, `columgo` no Raspberry Pi)
e a linha de comandos (`columgo-cli.exe` / `columgo`). Não há instalador,
registo, serviço, conta nem ligação à Internet. Pode copiar a pasta inteira
para onde quiser, incluindo um disco USB.

## Arranque sem administrador

No Windows, faça duplo clique em `ColumGo.exe`: não é pedida elevação de
privilégios e não aparece uma consola. No Raspberry Pi, execute `./columgo`.
Para usar a linha de comandos, abra uma consola na pasta do pacote e execute
`columgo-cli.exe --help` ou `./columgo-cli --help`.

## Diretório de dados

O ficheiro vazio `columgo.portable` já vem no pacote, ao lado dos executáveis.
Por isso os dados são criados na primeira utilização em `ColumGoData/` dentro
dessa mesma pasta, sem qualquer configuração. Aí aparecem `database/` (SQLite),
`media/`, `exports/`, `backups/` e `logs/`. O pacote e os dados viajam juntos.

Se retirar o ficheiro `columgo.portable`, a aplicação passa a usar o diretório
por utilizador: `%LOCALAPPDATA%\ColumGo` no Windows ou
`$XDG_DATA_HOME/columgo` (por omissão `~/.local/share/columgo`) no Linux.
Volte a colocar o ficheiro ao lado do executável para recuperar o modo portátil.
Feche sempre a aplicação antes de copiar a base de dados.

## Modo portátil

Não é preciso criar nem editar nada: basta manter `columgo.portable` ao lado do
executável. A pasta `ColumGoData/` é criada no primeiro arranque e é o único
sítio onde a cópia portátil escreve. Para transportar tudo, copie a pasta com a
aplicação fechada. Para voltar ao modo por utilizador, retire o ficheiro
marcador.

## Backup e restauro

Em **Definições**, use **Backup** para escrever uma cópia consistente da base
de dados e dos anexos. Na linha de comandos, os equivalentes são
`columgo-cli backup <destino>` e `columgo-cli restore <ficheiro>`. O restauro
escreve primeiro numa pasta nova e nunca substitui dados existentes sem
confirmação. Guarde uma cópia fora do computador.

## Impressão A4

Os documentos são gerados em A4 (595 × 842 pt) com fontes incorporadas. Na
**Genealogia** use **Guardar PDF** ou **Imprimir**; nos **Concursos** use
**Gerar relatório**. O ficheiro fica em `exports/` dentro do diretório de dados.
Imprima a 100 % de escala, sem ajustar à página, para respeitar as margens.
