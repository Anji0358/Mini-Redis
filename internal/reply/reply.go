package reply

type Kind int

const (
	SimpleString Kind = iota
	BulkString
	NullBulkString
	KindInteger
	Error
)

type Result struct {
	kind         Kind
	value        string
	integerValue int64
}

func NewSimpleString(val string) *Result {
	return &Result{
		kind:  SimpleString,
		value: val,
	}
}

func NewBulkString(val string) *Result {
	return &Result{
		kind:  BulkString,
		value: val,
	}
}

func NewNullBulkString() *Result {
	return &Result{
		kind: NullBulkString,
	}
}

func NewKindInteger(val int64) *Result {
	return &Result{
		kind:         KindInteger,
		integerValue: val,
	}
}

func NewError(val string) *Result {
	return &Result{
		kind:  Error,
		value: val,
	}
}

func (r *Result) Kind() Kind {
	return r.kind
}

func (r *Result) Value() string {
	return r.value
}

func (r *Result) IntegerValue() int64 {
	return r.integerValue
}
