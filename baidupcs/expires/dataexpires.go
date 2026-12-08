package expires

import (
	"time"
)

type (
	DataExpires interface {
		Data() any
		Expires
	}

	dataExpires struct {
		data any
		Expires
	}
)

func NewDataExpires(data any, dur time.Duration) DataExpires {
	return &dataExpires{
		data:    data,
		Expires: NewExpires(dur),
	}
}

func (de *dataExpires) Data() any {
	return de.data
}
