// Package c01 verifica o desafio 01. Não altere este arquivo.
package c01

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"

	queuev1 "queuelab/gen/queue/v1"
	"queuelab/gen/queue/v1/queuev1connect"
	"queuelab/lab/harness"
)

var Challenge = harness.Challenge{
	ID:    "01",
	Title: "Fila em memória",
	Run:   run,
}

type client = queuev1connect.QueueServiceClient

func run(s *harness.Session) {
	// Fase 1: corretude, com o broker compilado com -race.
	b := s.StartBroker(true)
	c := harness.GRPCClient(b.URL)

	s.Section("Contrato: filas")
	contractQueues(s, c, b)
	s.Section("Contrato: mensagens")
	contractMessages(s, c)
	s.Section("Concorrência (broker com -race)")
	concurrency(s, c, b)
	s.FinishBroker(b)

	// Fase 2: desempenho, broker sem -race.
	s.Section("Desempenho")
	b = s.StartBroker(false)
	performance(s, harness.GRPCClient(b.URL))
	s.FinishBroker(b)
}

// ---------------------------------------------------------------------------- contrato

func contractQueues(s *harness.Session, c client, b *harness.Broker) {
	s.Case("CreateQueue cria a fila e devolve name + created_at", func(ctx context.Context) error {
		before := time.Now().Add(-time.Second)
		r, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: "emails"}))
		if err != nil {
			return err
		}
		q := r.Msg.GetQueue()
		if q.GetName() != "emails" {
			return fmt.Errorf("name = %q, esperado %q", q.GetName(), "emails")
		}
		if q.GetCreatedAt() == nil {
			return fmt.Errorf("created_at vazio")
		}
		if t := q.GetCreatedAt().AsTime(); t.Before(before) || t.After(time.Now().Add(time.Second)) {
			return fmt.Errorf("created_at = %s, fora do momento da criação", t)
		}
		return nil
	})

	s.Case("CreateQueue é idempotente (mesmo created_at)", func(ctx context.Context) error {
		r1, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: "idem"}))
		if err != nil {
			return err
		}
		time.Sleep(20 * time.Millisecond)
		r2, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: "idem"}))
		if err != nil {
			return fmt.Errorf("segunda criação deveria funcionar: %w", err)
		}
		if !r1.Msg.GetQueue().GetCreatedAt().AsTime().Equal(r2.Msg.GetQueue().GetCreatedAt().AsTime()) {
			return fmt.Errorf("created_at mudou na segunda criação: %s → %s",
				r1.Msg.GetQueue().GetCreatedAt().AsTime(), r2.Msg.GetQueue().GetCreatedAt().AsTime())
		}
		return nil
	})

	s.Case("CreateQueue valida o nome (INVALID_ARGUMENT)", func(ctx context.Context) error {
		bad := []string{"", "com espaço", "fila.com", "ação", strings.Repeat("a", 81), "barra/no/meio"}
		for _, name := range bad {
			_, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: name}))
			if e := wantCode(err, connect.CodeInvalidArgument); e != nil {
				return fmt.Errorf("nome %q: %w", short(name), e)
			}
		}
		good := []string{"a", "A-b_9", strings.Repeat("z", 80)}
		for _, name := range good {
			if _, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: name})); err != nil {
				return fmt.Errorf("nome válido %q recusado: %w", short(name), err)
			}
		}
		return nil
	})

	s.Case("ListQueues lista todas, ordenadas por nome, sem repetir", func(ctx context.Context) error {
		r, err := c.ListQueues(ctx, req(&queuev1.ListQueuesRequest{}))
		if err != nil {
			return err
		}
		var names []string
		for _, q := range r.Msg.GetQueues() {
			names = append(names, q.GetName())
		}
		want := []string{"A-b_9", "a", "emails", "idem", strings.Repeat("z", 80)}
		if !sort.StringsAreSorted(names) {
			return fmt.Errorf("fora de ordem: %v", shortAll(names))
		}
		if fmt.Sprint(names) != fmt.Sprint(want) {
			return fmt.Errorf("filas = %v, esperado %v", shortAll(names), shortAll(want))
		}
		return nil
	})

	s.Case("fila inexistente: Send, Receive e Stats respondem NOT_FOUND", func(ctx context.Context) error {
		_, err := c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "nao-existe", Body: "x"}))
		if e := wantCode(err, connect.CodeNotFound); e != nil {
			return fmt.Errorf("SendMessage: %w", e)
		}
		_, err = c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "nao-existe"}))
		if e := wantCode(err, connect.CodeNotFound); e != nil {
			return fmt.Errorf("ReceiveMessage: %w", e)
		}
		_, err = c.GetQueueStats(ctx, req(&queuev1.GetQueueStatsRequest{QueueName: "nao-existe"}))
		if e := wantCode(err, connect.CodeNotFound); e != nil {
			return fmt.Errorf("GetQueueStats: %w", e)
		}
		return nil
	})

	s.Case("protocolo Connect: JSON via HTTP/1.1 (curl) também funciona", func(ctx context.Context) error {
		body := []byte(`{"name":"via-curl"}`)
		hreq, _ := http.NewRequestWithContext(ctx, "POST", b.URL+"/queue.v1.QueueService/CreateQueue", bytes.NewReader(body))
		hreq.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(hreq)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || !strings.Contains(string(data), `"via-curl"`) {
			return fmt.Errorf("HTTP %d: %s", resp.StatusCode, data)
		}
		_, err = harness.ConnectJSONClient(b.URL).SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "via-curl", Body: "oi"}))
		return err
	})
}

func contractMessages(s *harness.Session, c client) {
	s.Case("fila vazia: ReceiveMessage responde na hora com lista vazia", func(ctx context.Context) error {
		mustCreate(ctx, c, "vazia")
		start := time.Now()
		r, err := c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "vazia", MaxMessages: 10}))
		if err != nil {
			return err
		}
		if n := len(r.Msg.GetMessages()); n != 0 {
			return fmt.Errorf("%d mensagens numa fila vazia", n)
		}
		if d := time.Since(start); d > 300*time.Millisecond {
			return fmt.Errorf("demorou %s (long polling é assunto de outro desafio)", d.Round(time.Millisecond))
		}
		return nil
	})

	s.Case("SendMessage valida o body (vazio, 256 KiB, 256 KiB + 1)", func(ctx context.Context) error {
		mustCreate(ctx, c, "limites")
		_, err := c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "limites", Body: ""}))
		if e := wantCode(err, connect.CodeInvalidArgument); e != nil {
			return fmt.Errorf("body vazio: %w", e)
		}
		if _, err := c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "limites", Body: strings.Repeat("x", 262144)})); err != nil {
			return fmt.Errorf("body de exatamente 262144 bytes deveria ser aceito: %w", err)
		}
		_, err = c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "limites", Body: strings.Repeat("x", 262145)}))
		if e := wantCode(err, connect.CodeInvalidArgument); e != nil {
			return fmt.Errorf("body de 262145 bytes: %w", e)
		}
		// O limite é em bytes, não em caracteres: "ã" ocupa 2 bytes em UTF-8.
		_, err = c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "limites", Body: strings.Repeat("ã", 131073)}))
		if e := wantCode(err, connect.CodeInvalidArgument); e != nil {
			return fmt.Errorf("131073 × \"ã\" (262146 bytes, 131073 caracteres): %w", e)
		}
		return nil
	})

	s.Case("ReceiveMessage valida max_messages (0 vale 1; -1 e 11 são inválidos)", func(ctx context.Context) error {
		mustCreate(ctx, c, "max")
		for i := 0; i < 3; i++ {
			mustSend(ctx, c, "max", fmt.Sprint(i), nil)
		}
		for _, n := range []int32{-1, 11} {
			_, err := c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "max", MaxMessages: n}))
			if e := wantCode(err, connect.CodeInvalidArgument); e != nil {
				return fmt.Errorf("max_messages=%d: %w", n, e)
			}
		}
		r, err := c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "max"}))
		if err != nil {
			return err
		}
		if n := len(r.Msg.GetMessages()); n != 1 {
			return fmt.Errorf("max_messages omitido devolveu %d mensagens, esperado 1", n)
		}
		r, err = c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "max", MaxMessages: 10}))
		if err != nil {
			return err
		}
		if n := len(r.Msg.GetMessages()); n != 2 {
			return fmt.Errorf("max_messages=10 com 2 na fila devolveu %d", n)
		}
		return nil
	})

	s.Case("FIFO: 25 mensagens saem na ordem de entrada (10, 10, 5) com tudo preservado", func(ctx context.Context) error {
		mustCreate(ctx, c, "fifo")
		ids := map[string]bool{}
		before := time.Now().Add(-time.Second)
		for i := 0; i < 25; i++ {
			attrs := map[string]string{"seq": fmt.Sprint(i), "tipo": "confirmação"}
			id := mustSend(ctx, c, "fifo", fmt.Sprintf("ingresso 🎟️ São João #%02d", i), attrs)
			if id == "" {
				return fmt.Errorf("message_id vazio")
			}
			if ids[id] {
				return fmt.Errorf("message_id repetido: %s", id)
			}
			ids[id] = true
		}
		after := time.Now().Add(time.Second)
		next := 0
		for _, want := range []int{10, 10, 5, 0} {
			r, err := c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "fifo", MaxMessages: 10}))
			if err != nil {
				return err
			}
			msgs := r.Msg.GetMessages()
			if len(msgs) != want {
				return fmt.Errorf("lote com %d mensagens, esperado %d", len(msgs), want)
			}
			for _, m := range msgs {
				wantBody := fmt.Sprintf("ingresso 🎟️ São João #%02d", next)
				if m.GetBody() != wantBody {
					return fmt.Errorf("posição %d: body %q, esperado %q", next, m.GetBody(), wantBody)
				}
				if m.GetAttributes()["seq"] != fmt.Sprint(next) || m.GetAttributes()["tipo"] != "confirmação" {
					return fmt.Errorf("posição %d: attributes %v", next, m.GetAttributes())
				}
				if !ids[m.GetId()] {
					return fmt.Errorf("posição %d: id %q não é nenhum dos devolvidos pelo SendMessage", next, m.GetId())
				}
				if m.GetSentAt() == nil || m.GetSentAt().AsTime().Before(before) || m.GetSentAt().AsTime().After(after) {
					return fmt.Errorf("posição %d: sent_at inválido (%v)", next, m.GetSentAt())
				}
				next++
			}
		}
		return nil
	})

	s.Case("filas são independentes", func(ctx context.Context) error {
		mustCreate(ctx, c, "pagamentos")
		mustCreate(ctx, c, "notificacoes")
		mustSend(ctx, c, "pagamentos", "cobrar pedido 42", nil)
		r, err := c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "notificacoes", MaxMessages: 10}))
		if err != nil {
			return err
		}
		if len(r.Msg.GetMessages()) != 0 {
			return fmt.Errorf("mensagem de 'pagamentos' apareceu em 'notificacoes'")
		}
		r, err = c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "pagamentos", MaxMessages: 10}))
		if err != nil {
			return err
		}
		if len(r.Msg.GetMessages()) != 1 {
			return fmt.Errorf("'pagamentos' devolveu %d mensagens, esperado 1", len(r.Msg.GetMessages()))
		}
		return nil
	})

	s.Case("GetQueueStats acompanha send e receive", func(ctx context.Context) error {
		mustCreate(ctx, c, "stats")
		if n := stats(ctx, c, "stats"); n != 0 {
			return fmt.Errorf("fila nova com %d mensagens", n)
		}
		for i := 0; i < 7; i++ {
			mustSend(ctx, c, "stats", "m", nil)
		}
		if n := stats(ctx, c, "stats"); n != 7 {
			return fmt.Errorf("depois de 7 envios: %d", n)
		}
		if _, err := c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: "stats", MaxMessages: 3})); err != nil {
			return err
		}
		if n := stats(ctx, c, "stats"); n != 4 {
			return fmt.Errorf("depois de receber 3: %d, esperado 4", n)
		}
		return nil
	})
}

// ---------------------------------------------------------------------------- concorrência

func concurrency(s *harness.Session, c client, b *harness.Broker) {
	s.Case("32 CreateQueue simultâneos da mesma fila: um só created_at", func(ctx context.Context) error {
		var wg sync.WaitGroup
		times := make([]time.Time, 32)
		errs := make([]error, 32)
		for i := range 32 {
			wg.Go(func() {
				r, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: "corrida"}))
				errs[i] = err
				if err == nil {
					times[i] = r.Msg.GetQueue().GetCreatedAt().AsTime()
				}
			})
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				return fmt.Errorf("chamada %d: %w", i, err)
			}
			if !times[i].Equal(times[0]) {
				return fmt.Errorf("created_at diferentes entre chamadas simultâneas: %s e %s (duas filas foram criadas?)", times[0], times[i])
			}
		}
		return nil
	})

	s.Case("criar filas enquanto outras recebem mensagens", func(ctx context.Context) error {
		mustCreate(ctx, c, "movimentada")
		var wg sync.WaitGroup
		var firstErr atomic.Value
		for i := range 16 {
			wg.Go(func() {
				for j := range 25 {
					if _, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: fmt.Sprintf("dinamica-%d-%d", i, j)})); err != nil {
						firstErr.CompareAndSwap(nil, err)
						return
					}
				}
			})
			wg.Go(func() {
				for range 25 {
					if _, err := c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "movimentada", Body: "x"})); err != nil {
						firstErr.CompareAndSwap(nil, err)
						return
					}
					if _, err := c.ListQueues(ctx, req(&queuev1.ListQueuesRequest{})); err != nil {
						firstErr.CompareAndSwap(nil, err)
						return
					}
				}
			})
		}
		wg.Wait()
		if !b.Alive() {
			return fmt.Errorf("o broker morreu no meio do teste. Fim dos logs:\n%s", lastLines(b.Logs(), 15))
		}
		if e, ok := firstErr.Load().(error); ok {
			return e
		}
		if n := stats(ctx, c, "movimentada"); n != 400 {
			return fmt.Errorf("'movimentada' tem %d mensagens, esperado 400", n)
		}
		return nil
	})

	const producers, perProducer, consumers = 8, 1500, 8
	s.Case(fmt.Sprintf("%d produtores × %d msgs e %d consumidores ao mesmo tempo: nada perdido, nada duplicado", producers, perProducer, consumers), func(ctx context.Context) error {
		if !b.Alive() {
			return fmt.Errorf("o broker já não está rodando")
		}
		res := produceConsume(ctx, c, "concorrente", producers, perProducer, consumers, 90*time.Second)
		if res.err != nil {
			return res.err
		}
		if n := stats(ctx, c, "concorrente"); n != 0 {
			return fmt.Errorf("tudo foi recebido, mas GetQueueStats diz %d", n)
		}
		return nil
	})
}

type pcResult struct {
	total   int
	elapsed time.Duration
	err     error
}

// produceConsume: cada produtor manda "p<produtor>-<seq>" em ordem; consumidores recebem em lotes
// de 10. Confere perdas, duplicatas e a ordem por produtor vista por cada consumidor.
func produceConsume(ctx context.Context, c client, queue string, producers, perProducer, consumers int, timeout time.Duration) pcResult {
	mustCreate(ctx, c, queue)
	total := producers * perProducer
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		mu       sync.Mutex
		seen     = make(map[string]int, total)
		received atomic.Int64
		firstErr atomic.Value
		orderErr atomic.Value
		wg       sync.WaitGroup
	)
	fail := func(err error) { firstErr.CompareAndSwap(nil, err); cancel() }

	start := time.Now()
	for p := range producers {
		wg.Go(func() {
			for i := range perProducer {
				_, err := c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: queue, Body: fmt.Sprintf("p%d-%06d", p, i)}))
				if err != nil {
					fail(fmt.Errorf("produtor %d, mensagem %d: %w", p, i, err))
					return
				}
			}
		})
	}
	for range consumers {
		wg.Go(func() {
			last := make([]int, producers)
			for i := range last {
				last[i] = -1
			}
			for received.Load() < int64(total) && ctx.Err() == nil {
				r, err := c.ReceiveMessage(ctx, req(&queuev1.ReceiveMessageRequest{QueueName: queue, MaxMessages: 10}))
				if err != nil {
					if ctx.Err() == nil {
						fail(fmt.Errorf("ReceiveMessage: %w", err))
					}
					return
				}
				msgs := r.Msg.GetMessages()
				if len(msgs) == 0 {
					time.Sleep(time.Millisecond)
					continue
				}
				mu.Lock()
				for _, m := range msgs {
					seen[m.GetBody()]++
					var p, seq int
					if _, err := fmt.Sscanf(m.GetBody(), "p%d-%d", &p, &seq); err != nil || p < 0 || p >= producers {
						orderErr.CompareAndSwap(nil, fmt.Errorf("body inesperado %q", short(m.GetBody())))
						continue
					}
					if seq <= last[p] {
						orderErr.CompareAndSwap(nil, fmt.Errorf("FIFO quebrado: um consumidor recebeu p%d-%06d depois de p%d-%06d", p, seq, p, last[p]))
					}
					last[p] = seq
				}
				mu.Unlock()
				received.Add(int64(len(msgs)))
			}
		})
	}
	wg.Wait()
	elapsed := time.Since(start)

	if e, ok := firstErr.Load().(error); ok {
		return pcResult{err: e}
	}
	var dups, missing []string
	for p := range producers {
		for i := range perProducer {
			body := fmt.Sprintf("p%d-%06d", p, i)
			switch n := seen[body]; {
			case n == 0:
				missing = append(missing, body)
			case n > 1:
				dups = append(dups, fmt.Sprintf("%s (%d×)", body, n))
			}
		}
	}
	if len(missing) > 0 || len(dups) > 0 || received.Load() != int64(total) {
		return pcResult{err: fmt.Errorf("enviadas %d, recebidas %d: %d perdidas %v, %d duplicadas %v",
			total, received.Load(), len(missing), first(missing, 5), len(dups), first(dups, 5))}
	}
	if e, ok := orderErr.Load().(error); ok {
		return pcResult{err: e}
	}
	return pcResult{total: total, elapsed: elapsed}
}

// ---------------------------------------------------------------------------- desempenho

func performance(s *harness.Session, c client) {
	n := 60_000
	if s.Quick {
		n = 20_000
	}

	var throughput float64
	ok := s.Case(fmt.Sprintf("vazão com 16 produtores e 16 consumidores (%d msgs)", n), func(ctx context.Context) error {
		r := produceConsume(ctx, c, "vazao", 16, n/16, 16, 90*time.Second)
		if r.err != nil {
			return r.err
		}
		throughput = float64(r.total) / r.elapsed.Seconds()
		return nil
	})
	if ok {
		// Informativa: aqui o custo dominante é o gRPC e o próprio check, não a estrutura da fila.
		s.Metric("vazão produtor → consumidor", throughput, "msgs/s", "", true)
	}

	backlog := 300_000
	if s.Quick {
		backlog = 100_000
	}
	var drain float64
	ok = s.Case(fmt.Sprintf("fila acumulada: %d mensagens esperando, depois 16 consumidores esvaziam", backlog), func(ctx context.Context) error {
		mustCreate(ctx, c, "acumulada")
		if err := parallel(ctx, 32, backlog, func(ctx context.Context, i int) error {
			_, err := c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: "acumulada", Body: fmt.Sprintf("pedido-%07d", i)}))
			return err
		}); err != nil {
			return err
		}
		if got := stats(ctx, c, "acumulada"); got != int64(backlog) {
			return fmt.Errorf("GetQueueStats = %d, esperado %d", got, backlog)
		}
		start := time.Now()
		var received atomic.Int64
		var firstErr atomic.Value
		dctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		var wg sync.WaitGroup
		for range 16 {
			wg.Go(func() {
				for received.Load() < int64(backlog) && dctx.Err() == nil {
					r, err := c.ReceiveMessage(dctx, req(&queuev1.ReceiveMessageRequest{QueueName: "acumulada", MaxMessages: 10}))
					if err != nil {
						if dctx.Err() == nil {
							firstErr.CompareAndSwap(nil, err)
						}
						return
					}
					if len(r.Msg.GetMessages()) == 0 {
						return
					}
					received.Add(int64(len(r.Msg.GetMessages())))
				}
			})
		}
		wg.Wait()
		if e, ok := firstErr.Load().(error); ok {
			return e
		}
		if got := received.Load(); got != int64(backlog) {
			return fmt.Errorf("recebidas %d de %d em 90s", got, backlog)
		}
		drain = float64(backlog) / time.Since(start).Seconds()
		return nil
	})
	if ok {
		s.Metric("vazão para esvaziar a fila acumulada", drain, "msgs/s", "≥ 50000", drain >= 50000)
	}
}

// ---------------------------------------------------------------------------- utilitários

func req[T any](m *T) *connect.Request[T] { return connect.NewRequest(m) }

func mustCreate(ctx context.Context, c client, name string) {
	if _, err := c.CreateQueue(ctx, req(&queuev1.CreateQueueRequest{Name: name})); err != nil {
		panic(fmt.Sprintf("CreateQueue(%q): %v", name, err))
	}
}

func mustSend(ctx context.Context, c client, queue, body string, attrs map[string]string) string {
	r, err := c.SendMessage(ctx, req(&queuev1.SendMessageRequest{QueueName: queue, Body: body, Attributes: attrs}))
	if err != nil {
		panic(fmt.Sprintf("SendMessage(%q): %v", queue, err))
	}
	return r.Msg.GetMessageId()
}

func stats(ctx context.Context, c client, queue string) int64 {
	r, err := c.GetQueueStats(ctx, req(&queuev1.GetQueueStatsRequest{QueueName: queue}))
	if err != nil {
		panic(fmt.Sprintf("GetQueueStats(%q): %v", queue, err))
	}
	return r.Msg.GetApproximateNumberOfMessages()
}

func wantCode(err error, code connect.Code) error {
	if err == nil {
		return fmt.Errorf("esperado erro %s, veio sucesso", code)
	}
	if got := connect.CodeOf(err); got != code {
		return fmt.Errorf("esperado %s, veio %s (%v)", code, got, err)
	}
	return nil
}

func parallel(ctx context.Context, workers, n int, fn func(ctx context.Context, i int) error) error {
	var next atomic.Int64
	var firstErr atomic.Value
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				i := int(next.Add(1)) - 1
				if i >= n || firstErr.Load() != nil {
					return
				}
				if err := fn(ctx, i); err != nil {
					firstErr.CompareAndSwap(nil, err)
					return
				}
			}
		})
	}
	wg.Wait()
	if e, ok := firstErr.Load().(error); ok {
		return e
	}
	return nil
}

func short(s string) string {
	if len(s) > 20 {
		return fmt.Sprintf("%s…(%d bytes)", s[:12], len(s))
	}
	return s
}

func shortAll(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = short(s)
	}
	return out
}

func first(ss []string, n int) []string {
	if len(ss) > n {
		return ss[:n]
	}
	return ss
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
