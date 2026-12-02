# Desafio 01: Fila em memória

> Notas relacionadas: `[[Message Queue]]`, `[[Producer]]`, `[[Consumer]]`, `[[Message]]`, `[[SQS]]`

## Contexto

Na Bilheteria, o `POST /orders` faz tudo na mesma requisição: grava o pedido, cobra o cartão e
manda o email de confirmação. Na sexta à noite, o provedor de email ficou lento:

> **#201 · Suporte:** "Clientes dizem que a compra fica girando 30 segundos e às vezes dá erro.
> Mas o cartão foi cobrado!"

> **#202 · Plataforma:** "O `POST /orders` está esperando o SMTP responder. Se o email cai, a
> compra cai junto."

O time decidiu tirar o email do caminho da compra: o pedido vira uma **mensagem** numa fila, e um
serviço separado manda os emails no ritmo dele. A diretoria quer entender como uma fila funciona
por dentro antes de contratar o SQS. Por isso o time vai construir o próprio broker, o
**Carteiro**, e você escreve a primeira versão.

## Sua missão

Implementar o `QueueService` de [`proto/queue/v1/queue.proto`](../../proto/queue/v1/queue.proto)
em `broker/`, com tudo **em memória**:

| RPC | Comportamento |
|---|---|
| `CreateQueue` | Cria a fila. Idempotente: se ela já existe, devolve a mesma, com o mesmo `created_at`. Nome com 1 a 80 caracteres em `[A-Za-z0-9_-]` |
| `ListQueues` | Todas as filas, ordenadas por nome |
| `SendMessage` | Põe a mensagem no fim da fila. `body` com 1 a 262144 **bytes**. Gera um `id` único e o `sent_at` |
| `ReceiveMessage` | Retira até `max_messages` (1 a 10; 0 vale 1) do início da fila. Fila vazia devolve lista vazia na hora |
| `GetQueueStats` | Quantas mensagens estão esperando |

Erros: `INVALID_ARGUMENT` para entrada fora das regras, `NOT_FOUND` para fila que não existe.

Nesta versão, **receber uma mensagem a remove da fila**. Guarde essa frase: o próximo desafio
começa por ela.

## Regras

- Seu código vai em `broker/`. Organize como quiser: mais arquivos, `broker/internal/...`, testes.
  O `broker/cmd/broker/main.go` já sobe o servidor; só mexa nele se tiver um motivo.
- Só a biblioteca padrão do Go (além do Connect e do protobuf, que já estão no `go.mod`). Não vale
  usar Redis, banco de dados ou uma biblioteca de fila: a fila é você quem escreve.
- Não altere `proto/`, `gen/`, `lab/` nem `challenges/*/check.go`.

## Critérios de aceite (`make check C=01`)

| Bloco | O que é verificado |
|---|---|
| Contrato | Todas as regras da tabela acima, inclusive casos de borda, por gRPC e por JSON (curl) |
| Concorrência | Muitos produtores e consumidores ao mesmo tempo: **nenhuma mensagem perdida ou duplicada**, ordem preservada por produtor, broker de pé. O broker roda compilado com **`-race`** e qualquer data race reprova |
| Desempenho | Esvaziar uma fila com 300 mil mensagens acumuladas a **≥ 50 mil msgs/s** (a vazão produtor → consumidor é só informativa) |

`make check C=01 Q=1` roda uma versão mais curta para iterar. A avaliação usa o check completo.

## Como testar na mão

```bash
make run                                  # broker em :8080

# protocolo Connect: JSON puro, funciona com curl
curl -s localhost:8080/queue.v1.QueueService/CreateQueue \
  -H 'Content-Type: application/json' -d '{"name":"emails"}'
curl -s localhost:8080/queue.v1.QueueService/SendMessage \
  -H 'Content-Type: application/json' \
  -d '{"queueName":"emails","body":"pedido 42 confirmado","attributes":{"tipo":"confirmacao"}}'
curl -s localhost:8080/queue.v1.QueueService/ReceiveMessage \
  -H 'Content-Type: application/json' -d '{"queueName":"emails","maxMessages":10}'

# gRPC de verdade (o mesmo que os serviços da fase 2 vão usar)
grpcurl -plaintext -import-path proto -proto queue/v1/queue.proto \
  -d '{"queue_name":"emails"}' localhost:8080 queue.v1.QueueService/GetQueueStats
```

Escreva também seus próprios testes (`make test` roda `go test -race ./broker/...`). Você pode
testar o `Service` direto, chamando os métodos em Go, sem subir o servidor.

## Dicas

Abra só se travar, e um nível de cada vez.

### Estrutura de dados da fila

<details><summary>Nível 1</summary>

Pense no custo de cada operação: `send` coloca no fim e `receive` tira do começo. Na estrutura que
você escolheu, quanto custa tirar do começo quando há 300 mil itens?

</details>

<details><summary>Nível 2</summary>

Um slice do Go em que você "remove o primeiro" copiando o resto para trás é O(n) por remoção.
Alternativas: um índice de cabeça que anda (e uma compactação de vez em quando), `q = q[1:]`
(entenda o que acontece com o array por baixo), `container/list` ou um ring buffer. Cada uma tem um
custo de memória diferente. Qual você escolheu, e por quê?

</details>

### Concorrência

<details><summary>Nível 1</summary>

Cada requisição chega numa goroutine própria. Quais dados são compartilhados entre essas goroutines?
Rode `make test` com um teste que chama `SendMessage` e `ReceiveMessage` de várias goroutines.

</details>

<details><summary>Nível 2</summary>

Há dois níveis de estado: o **mapa de filas** (muda pouco, é lido o tempo todo) e **cada fila**
(muda a cada mensagem). `sync.Mutex`, `sync.RWMutex`, um lock por fila, um lock global... O que
cada opção bloqueia? Atenção ao `CreateQueue` concorrente: "verificar se existe, depois criar" são
dois passos.

</details>

### Erros e detalhes do contrato

<details><summary>Nível 1</summary>

`connect.NewError(connect.CodeNotFound, err)` devolve o código certo tanto em gRPC quanto em JSON.
`timestamppb.Now()` e `timestamppb.New(t)` convertem horários.

</details>

<details><summary>Nível 2</summary>

`len(s)` de uma string em Go conta **bytes**, não caracteres (`utf8.RuneCountInString` conta
caracteres). Para o `id`, `crypto/rand` + `hex` resolve, sem dependência nova.

</details>

## Perguntas de reflexão

Responda no `SOLUCAO.md` com suas palavras, citando o seu código e os números do seu check.

1. Um consumidor recebe a mensagem do pedido 42 e o processo morre antes de mandar o email. O que
   acontece com essa mensagem no seu Carteiro? Qual das três semânticas de entrega da sua nota
   `[[Message Queue]]` o Carteiro oferece hoje?
2. A sua nota lista **Durable** e **In-memory** como características de uma fila. O Carteiro é
   durável? O que acontece com as mensagens se o processo reiniciar? Dá para ter as duas coisas ao
   mesmo tempo, e a que custo?
3. Onde ficaram os seus locks (global, por fila, RW)? O que cada requisição bloqueia? Se testou
   mais de uma opção, mostre os números.
4. A fila entrega em ordem FIFO, mas com 8 consumidores o email do pedido 2 pode sair antes do
   email do pedido 1. Como? Nesse cenário, a ordem da fila ainda garante o quê?
5. Por que o check compila o broker com `-race`? Dê um exemplo concreto do que um data race no
   seu `ReceiveMessage` causaria (qual mensagem, entregue a quem).
6. O campo se chama `approximate_number_of_messages`, como no SQS. No seu broker o número é exato.
   Por que um broker distribuído como o SQS não consegue (ou não quer) dar o número exato?
