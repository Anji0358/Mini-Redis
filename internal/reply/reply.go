package reply

type Kind int

const (
	SimpleString Kind = iota
	BulkString
	NullBulkString
)

type Result struct {
	kind  Kind
	value string
}

func NewSimpleString(str string) *Result {
	return &Result{
		SimpleString,
		str,
	}
}

func NewBulkString(str string) *Result {
	return &Result{
		BulkString,
		str,
	}
}

func NewNullBulkString() *Result {
	return &Result{
		kind: NullBulkString,
	}
}

func (r *Result) Kind() Kind {
	return r.kind
}

func (r *Result) Value() string {
	return r.value
}
