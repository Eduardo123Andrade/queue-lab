# queue-lab

Laboratório para estudar **filas de mensagens** construindo uma do zero. Na fase 1, você escreve o
**Carteiro**, um broker de filas em Go com API gRPC/Connect inspirada no Amazon SQS. Na fase 2,
os serviços da **Bilheteria** (Node/TS) passam a se comunicar por ele, com o broker rodando num
container.

Os conceitos vêm das notas do Obsidian em `Development/Queue/` e `Development/cloud/AWS/SQS/`.

## Requisitos

- Go 1.26+
- [`buf`](https://buf.build/docs/installation) (só para regenerar código quando o `.proto` muda)
- `grpcurl` (opcional, para testar gRPC na mão)
- Docker + Docker Compose (fase 2)

## Comandos

```bash
make run           # sobe o seu broker em :8080
make test          # seus testes: go test -race ./broker/...
make check C=01    # verificação do desafio 01 (Q=1 para a versão curta)
make gen           # regenera gen/ a partir de proto/ (só quando um desafio mudar o contrato)
```

## Estrutura

```
proto/queue/v1/queue.proto   contrato do broker (cresce a cada desafio)
gen/                         código gerado (buf generate), não edite
broker/                      SEU código: o Carteiro
  cmd/broker/main.go         sobe o servidor HTTP (h2c: gRPC + Connect/JSON)
lab/                         motor de verificação (não edite)
challenges/NN-slug/          README.md (enunciado), check.go (verificação), SOLUCAO.md (você preenche)
                             AVALIACAO.md e REFERENCIA.md aparecem depois da avaliação
PROGRESSO.md                 status, notas, decisões e o TODO das notas do Obsidian
```

## Como funciona cada desafio

1. Leia `challenges/NN-*/README.md`: contexto, regras e critérios de aceite.
2. Crie uma branch: `git switch -c desafio-NN`. A avaliação usa o diff dela contra a `main`.
3. Implemente em `broker/` e rode `make check C=NN` até aparecer ✅.
4. Preencha `challenges/NN-*/SOLUCAO.md` (decisões, resultado do check, reflexões).
5. Peça ao Claude: **"avalie o desafio NN"**. A avaliação fica em `AVALIACAO.md` e o resumo no `PROGRESSO.md`.
6. Depois da avaliação, faça merge na `main`. O próximo desafio parte do **seu** broker.

As dicas ficam em blocos `<details>` no enunciado, em níveis progressivos. Abra só se travar.

## Avaliação

**Automática (`make check`)**: testes caixa-preta contra o seu broker rodando de verdade.
O check sobe o processo, fala gRPC com ele, gera carga concorrente e, nos desafios de durabilidade,
derruba o processo com `kill -9`. Na fase de corretude, o broker roda com o **race detector** do Go.

**Revisão (Claude)**: o check só diz *se* funcionou. A revisão olha *como*. Nota de 0 a 3 em cada critério:

| Critério | O que se avalia |
|---|---|
| Design | Estrutura de dados e modelo de concorrência adequados ao problema, sem excessos |
| Corretude | Garantias certas sob concorrência e falha, inclusive nos casos que o check não pega |
| Trade-offs | Entende o custo do que fez (latência, memória, disco, garantias de entrega) |
| Código | Go idiomático, limpo, testado, sem gambiarra para passar no check |
| Entendimento | Respostas de reflexão com as próprias palavras, ligadas às notas e aos números |

A **solução de referência** (`REFERENCIA.md`) só é escrita depois que você resolve.

## Trilha

O status de cada desafio fica em [PROGRESSO.md](PROGRESSO.md).

### Fase 1: o broker (Go)

| # | Desafio | Conceitos |
|---|---|---|
| 01 | [Fila em memória](challenges/01-fila-em-memoria/README.md) | producer, consumer, message, FIFO, concorrência em Go |
| 02 | O email que nunca chegou | ack, visibility timeout, at-least-once |
| 03 | A mensagem envenenada | retries, `maxReceiveCount`, Dead Letter Queue, redrive |
| 04 | O broker reiniciou | durabilidade, WAL, fsync, recuperação após `kill -9` |
| 05 | Cobrado duas vezes | idempotência, deduplicação, "exactly-once" |
| 06 | Consumidores ansiosos | long polling, delay queue, retenção |
| 07 | A ordem dos eventos | FIFO por chave (message group), particionamento |
| 08 | Um evento, vários interessados | fan-out, tópico → filas (SNS + SQS) |
| 09 | Black Friday | batch, prioridade, backpressure, métricas para autoscaling |

### Fase 2: integração (Node/TS + Docker)

| # | Desafio | Conceitos |
|---|---|---|
| 10 | O Carteiro vai para um container | Dockerfile multi-stage, healthcheck, volume, rede do compose, SDK `queue-client` em TS |
| 11 | Bilheteria assíncrona | pedidos → pagamento → emissão → notificação, ack, consumidor idempotente |
| 12 | Caos | o check derruba o broker e os consumidores; nenhum pedido perdido ou cobrado duas vezes; DLQ e reprocessamento |
| 13 | Escala | mais consumidores pelo tamanho da fila, message groups por evento, fan-out de "pedido pago" |
| 14 | Trocando pelo SQS | o mesmo SDK falando com SQS (LocalStack): o que muda, o que o Carteiro fazia diferente |
