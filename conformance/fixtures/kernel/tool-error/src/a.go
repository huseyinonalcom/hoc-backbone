package src

func helper() int { return 1 }

func run() int { return helper() }

// The fixture is harvested rather than executed.
var _ = run
