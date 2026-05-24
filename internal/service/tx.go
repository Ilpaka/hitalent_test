package service

import "context"

// Реализуется repository.TxManager, в тестах подменяем fake-ом
type Transactor interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}
