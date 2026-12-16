package app

func dbQuery() {}

func captureAndReturn() func() {
	n := 0
	handle := dbQuery
	return func() {
		n++
		handle()
		dbQuery()
	}
}

func mutateCaptured() {
	n := 0
	inc := func() { n++ }
	inc()
	_ = n
}

func each(items []int, fn func(int)) {
	for _, x := range items {
		fn(x)
	}
}

func higherOrder() {
	each([]int{1}, func(x int) {
		_ = x
		dbQuery()
	})
	go func() { dbQuery() }()
	defer func() { dbQuery() }()
}

func viaChannel(ch chan func()) {
	ch <- func() { dbQuery() }
}

func withTx(fn func()) { fn() }

func inlineCallback() {
	withTx(func() { dbQuery() })
}

func makeQueryFn() func() {
	return func() { dbQuery() }
}

func invokeReturned() {
	makeQueryFn()()
}

type Handler func()

type box struct {
	Run Handler
}

type Runner interface {
	Run()
}

type runner struct{}

func named() {}

var Handle Handler = named

var handlers = box{Run: func() { named() }}

func (b box) Method() { named() }

func (runner) Run() { named() }

func shapes() {
	Handle()
	handlers.Run()
	var r Runner = runner{}
	r.Run()
	go named()
	defer named()
	_ = named
}

// These fixture entry points are harvested rather than called.
var _ = []any{captureAndReturn, mutateCaptured, higherOrder, viaChannel, inlineCallback, invokeReturned, shapes}
