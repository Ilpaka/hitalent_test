package repository

import "encoding/json"

// Nullable[T] различает три состояния поля в PATCH-запросе:
//
//   {"parent_id": 5}    → Set=true,  Value=*int64(5)   // обновить на значение
//   {"parent_id": null} → Set=true,  Value=nil         // обнулить
//   {}                  → Set=false, Value=nil         // не трогать
//
// Стандартный *T этого не различает: оба последних случая дают nil.
type Nullable[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON вызывается ТОЛЬКО когда ключ присутствует в JSON.
// Отсутствующий ключ оставит структуру в zero-value (Set=false), что нам и нужно.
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

// MarshalJSON для симметрии (на случай если будем когда-то сериализовать).
func (n Nullable[T]) MarshalJSON() ([]byte, error) {
	if !n.Set || n.Value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*n.Value)
}
