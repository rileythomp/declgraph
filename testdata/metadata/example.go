package metadata

// Shared values.
var (
	// Dependent value.
	later         = first + 1 // calculated
	first, second = pair()
)

func pair() (int, int) { return 1, 2 }

type Item struct{}

// Apply updates the item.
func (*Item) Apply(values ...int) error {
	return nil
}

func init() {}
func init() {}
