package order

import (
	"github.com/x/y/internal/domain/price"
)

type Item struct{ N int }

type Base struct{}

type Set[T any] struct{}

type Money = price.Price

type Order struct {
	Lines  map[string][]*Item
	Total  price.Price
	Tags   Set[Item]
	hidden [2]*Base
}

type Child struct {
	Base
}

type Holder struct {
	Cost Money
}

type Reader interface {
	Read() Item
}

type Code string
