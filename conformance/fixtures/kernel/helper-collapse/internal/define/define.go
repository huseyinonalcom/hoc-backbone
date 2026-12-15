package define

type Props struct {
	ID      string
	Handler func()
}

type Fn struct{ Props }

func DefineFn(p Props) *Fn { return &Fn{p} }
