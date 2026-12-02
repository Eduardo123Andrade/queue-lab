// Package broker é o Carteiro: a implementação do QueueService (proto/queue/v1/queue.proto).
//
// Este pacote é seu. Organize como quiser (mais arquivos, subpacotes em broker/internal/...),
// desde que New() devolva algo que implemente queuev1connect.QueueServiceHandler.
package broker

import (
	"context"

	"connectrpc.com/connect"

	queuev1 "queuelab/gen/queue/v1"
	"queuelab/gen/queue/v1/queuev1connect"
)

type Service struct {
	// Métodos que você ainda não implementou respondem CodeUnimplemented.
	queuev1connect.UnimplementedQueueServiceHandler
}

func New() *Service {
	return &Service{}
}

func (s *Service) CreateQueue(ctx context.Context, req *connect.Request[queuev1.CreateQueueRequest]) (*connect.Response[queuev1.CreateQueueResponse], error) {
	return nil, connect.NewError(connect.CodeUnimplemented, nil)
}
