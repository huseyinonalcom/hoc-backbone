package warning

// Warning is a config diagnostic produced outside lowering.
type Warning struct {
	ID      string
	Key     string
	Kind    string // target kind override ("adapter"); "" = "config"
	Message string
	Detail  string
}
