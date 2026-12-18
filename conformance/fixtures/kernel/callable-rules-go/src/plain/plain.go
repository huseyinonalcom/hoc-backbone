package plain

import "example.com/callables/src/restricted"

func Plain() {
	go func() {
		restricted.Target.Restricted()
	}()
}
