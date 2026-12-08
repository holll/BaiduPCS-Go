package converter_test

import (
	"fmt"
	"github.com/qjfoidnh/BaiduPCS-Go/pcsutil/converter"
	"testing"
)

func TestShortDisplay(t *testing.T) {
	for i := range 20 {
		fmt.Println([]byte(converter.ShortDisplay("\u0000我我\u0000我我我我", i)))
	}
}
