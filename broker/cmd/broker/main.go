// Ponto de entrada do Carteiro. Só sobe o servidor HTTP: a lógica fica em broker/.
//
// Variáveis de ambiente:
//
//	PORT      porta HTTP (padrão 8080)
//	DATA_DIR  diretório para dados do broker (usado a partir dos desafios de durabilidade)
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"queuelab/broker"
	"queuelab/gen/queue/v1/queuev1connect"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	mux := http.NewServeMux()
	path, handler := queuev1connect.NewQueueServiceHandler(broker.New())
	mux.Handle(path, handler)

	// gRPC exige HTTP/2. Sem TLS (rede interna / docker), isso é HTTP/2 "cleartext" (h2c).
	// HTTP/1.1 continua aceito para o protocolo Connect (curl com JSON).
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetUnencryptedHTTP2(true)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           mux,
		Protocols:         protocols,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("carteiro ouvindo em :%s", port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("servidor: %v", err)
		}
	}()

	<-ctx.Done()
	log.Print("desligando...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
