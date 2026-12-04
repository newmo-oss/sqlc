package postgresql

import (
	"fmt"
	"sync"
)

var parseTreeVersion = sync.OnceValue(func() int32 {
	result, err := Parse("SELECT 1")
	if err != nil {
		panic(fmt.Sprintf("failed to parse for parse tree version: %v", err))
	}
	return result.GetVersion()
})
