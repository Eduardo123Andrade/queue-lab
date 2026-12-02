# Progresso

Fonte da verdade sobre onde o estudo está. Atualizado a cada avaliação e a cada decisão nova.
Uma sessão nova do Claude deve ler este arquivo antes de qualquer coisa.

## Status dos desafios

| # | Desafio | Status | Nota | Pontos fortes | A reforçar |
|---|---|---|---|---|---|
| 01 | Fila em memória | disponível | | | |
| 02 | O email que nunca chegou | planejado | | | |
| 03 | A mensagem envenenada | planejado | | | |
| 04 | O broker reiniciou | planejado | | | |
| 05 | Cobrado duas vezes | planejado | | | |
| 06 | Consumidores ansiosos | planejado | | | |
| 07 | A ordem dos eventos | planejado | | | |
| 08 | Um evento, vários interessados | planejado | | | |
| 09 | Black Friday | planejado | | | |
| 10 | O Carteiro vai para um container | planejado | | | |
| 11 | Bilheteria assíncrona | planejado | | | |
| 12 | Caos | planejado | | | |
| 13 | Escala | planejado | | | |
| 14 | Trocando pelo SQS | planejado | | | |

Status possíveis: `planejado` → `disponível` → `em andamento` → `concluído`.
Nota = soma da rubrica (5 critérios × 0-3 = máx. 15). Detalhes em `challenges/NN-*/AVALIACAO.md`.

## Decisões tomadas

- 2026-12-02: Projeto criado no formato do `database-lab` (desafios, check automático, avaliação,
  referência só depois). Duas fases: 01-09 o broker em Go, 10-14 a integração em Node/TS com Docker.
- 2026-12-02: Protocolo **Connect** (`connect-go`): o mesmo handler atende gRPC (os serviços usam)
  e Connect/JSON via HTTP/1.1 (curl funciona). Escolhido no lugar de gRPC puro para não perder a
  praticidade de testar na mão. Servidor h2c (HTTP/2 sem TLS) via `http.Protocols` do Go 1.24+.
- 2026-12-02: Fase 2 em **Node/TS** (stack principal do aluno), o que também prova que o broker
  funciona com qualquer linguagem.
- 2026-12-02: Aluno conhece a sintaxe de Go e já fez algumas coisas: o esqueleto do 01 traz só o
  servidor (`main.go`) e um `Service` com o `Unimplemented` embutido; a lógica da fila é toda dele.
- 2026-12-02: O contrato (`proto/`) é fornecido e evoluído pelo Claude a cada desafio (o check
  precisa de um contrato fixo). `gen/` é commitado.
- 2026-12-02: Check em Go, caixa-preta: compila o broker do aluno, sobe numa porta livre e fala
  gRPC. Corretude com `-race` (data race reprova); desempenho com build normal.
- 2026-12-02: Só biblioteca padrão no broker (além de Connect/protobuf). Fila escrita pelo aluno.

## Em aberto (decidir antes do bloco correspondente)

- [ ] Fase 2: os serviços da Bilheteria reaproveitam o código do `database-lab` (Postgres incluso)
      ou são serviços novos e mínimos, focados só na comunicação pela fila?
- [ ] Fase 2: o SDK `queue-client` em TS fica num pacote do workspace (`services/packages/queue-client`)?
- [ ] Desafio 14: LocalStack para simular o SQS, ou uma conta AWS de verdade (free tier)?
- [ ] Desafio 04 (durabilidade): medir o custo do `fsync` por mensagem vs em grupo (group commit)?
      É uma boa métrica com dois lados, como o lock pessimista do database-lab.

## TODO: notas do Obsidian

Sugestões que saem das avaliações. Marque `[x]` quando aplicar no vault.

- [ ] `Development/cloud/AWS/Database/DyanamoDB.md`: nome do arquivo com erro de digitação (DynamoDB).
