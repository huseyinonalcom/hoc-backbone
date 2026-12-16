package define

type Props struct {
	ID      string
	Handler func()
}

type Other struct{ Props }

func DefineFn(p Props) *Other { return &Other{p} }
