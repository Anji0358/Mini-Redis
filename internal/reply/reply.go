package reply

type Kind int

const (
	SimpleString Kind = iota
)

type Result struct {
	kind  Kind
	value string
}

func NewSimpleString(str string) *Result {
	result := &Result{
		SimpleString,
		str,
	}

	return result
}

func (r *Result) Kind() Kind {
	return r.kind
}

func (r *Result) Value() string {
	return r.value
}
