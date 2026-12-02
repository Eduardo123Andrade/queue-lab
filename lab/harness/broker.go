package harness

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"connectrpc.com/connect"

	queuev1 "queuelab/gen/queue/v1"
	"queuelab/gen/queue/v1/queuev1connect"
)

// Broker é um processo do Carteiro do aluno, compilado e iniciado pelo check.
type Broker struct {
	Race    bool
	URL     string
	DataDir string

	bin  string
	port int
	cmd  *exec.Cmd
	logs *syncBuffer
	done chan struct{}
	// Logs de todas as execuções (o broker pode ser reiniciado).
	allLogs strings.Builder
}

// BuildBroker compila ./broker/cmd/broker. Com race=true, usa o race detector.
func BuildBroker(root string, race bool) (*Broker, error) {
	dir, err := os.MkdirTemp("", "queuelab-")
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(dir, "broker")
	args := []string{"build", "-o", bin}
	if race {
		args = append(args, "-race")
	}
	args = append(args, "./broker/cmd/broker")
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("go build falhou:\n%s", out)
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	return &Broker{
		Race:    race,
		bin:     bin,
		port:    port,
		URL:     fmt.Sprintf("http://127.0.0.1:%d", port),
		DataDir: filepath.Join(dir, "data"),
	}, nil
}

// Start inicia o processo e espera ele responder ListQueues.
func (b *Broker) Start() error {
	if err := os.MkdirAll(b.DataDir, 0o755); err != nil {
		return err
	}
	b.logs = &syncBuffer{}
	b.cmd = exec.Command(b.bin)
	b.cmd.Env = append(os.Environ(), fmt.Sprintf("PORT=%d", b.port), "DATA_DIR="+b.DataDir)
	b.cmd.Stdout = b.logs
	b.cmd.Stderr = b.logs
	if err := b.cmd.Start(); err != nil {
		return err
	}
	b.done = make(chan struct{})
	go func() { _ = b.cmd.Wait(); close(b.done) }()

	client := GRPCClient(b.URL)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-b.done:
			return fmt.Errorf("o broker terminou durante a inicialização:\n%s", b.logs.String())
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		_, err := client.ListQueues(ctx, connect.NewRequest(&queuev1.ListQueuesRequest{}))
		cancel()
		if err == nil {
			return nil
		}
		// Unimplemented também prova que o servidor está de pé.
		if connect.CodeOf(err) == connect.CodeUnimplemented {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.Kill()
	return fmt.Errorf("o broker não respondeu em 15s. Logs:\n%s", b.logs.String())
}

// Alive diz se o processo ainda está rodando (um panic ou "concurrent map writes" o derruba).
func (b *Broker) Alive() bool {
	select {
	case <-b.done:
		return false
	default:
		return true
	}
}

// Stop manda SIGTERM e espera até 5s; depois, SIGKILL.
func (b *Broker) Stop() {
	if b.cmd == nil || !b.Alive() {
		b.collect()
		return
	}
	_ = b.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-b.done:
	case <-time.After(5 * time.Second):
		_ = b.cmd.Process.Kill()
		<-b.done
	}
	b.collect()
}

// Kill simula uma queda (kill -9): nada de shutdown gracioso.
func (b *Broker) Kill() {
	if b.cmd != nil && b.Alive() {
		_ = b.cmd.Process.Kill()
		<-b.done
	}
	b.collect()
}

func (b *Broker) collect() {
	if b.logs != nil {
		b.allLogs.WriteString(b.logs.String())
		b.logs = nil
	}
}

// Logs devolve tudo o que o broker escreveu (todas as execuções até agora).
func (b *Broker) Logs() string {
	s := b.allLogs.String()
	if b.logs != nil {
		s += b.logs.String()
	}
	return s
}

func (b *Broker) Cleanup() {
	_ = os.RemoveAll(filepath.Dir(b.bin))
}

// GRPCClient fala gRPC de verdade (HTTP/2 sem TLS), como os serviços da fase 2.
func GRPCClient(url string) queuev1connect.QueueServiceClient {
	p := new(http.Protocols)
	p.SetUnencryptedHTTP2(true)
	hc := &http.Client{Transport: &http.Transport{Protocols: p, MaxIdleConnsPerHost: 64}}
	return queuev1connect.NewQueueServiceClient(hc, url, connect.WithGRPC())
}

// ConnectJSONClient usa o protocolo Connect com JSON sobre HTTP/1.1 (o mesmo que um curl).
func ConnectJSONClient(url string) queuev1connect.QueueServiceClient {
	return queuev1connect.NewQueueServiceClient(http.DefaultClient, url, connect.WithProtoJSON())
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}
