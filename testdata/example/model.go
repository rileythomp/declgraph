package example

const (
	base  = 1
	first = base + iota
	second
)

var left, right = first, second

type ID int
type Item struct{}
type ItemAlias = Item
type Reader interface{ Read() Item }
type Store[T any] struct{}

func (*Store[T]) Read() Item { return Item{} }

func (Item) hidden() {}
