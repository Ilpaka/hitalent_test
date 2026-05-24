package repository

import "encoding/json"

// Различает три состояния поля в JSON: отсутствует, null, значение.
// Нужно для PATCH: {"parent_id": null} и {} интерпретируются по-разному.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON вызывается только если ключ есть в JSON,
// поэтому при отсутствии поля Set остаётся false
func (n *Nullable[T]) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	n.Value = &v
	return nil
}

func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if !n.Set || n.Value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*n.Value)
}
