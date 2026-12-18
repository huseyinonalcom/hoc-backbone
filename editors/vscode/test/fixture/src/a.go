package src

type In struct{ ID string }
type Thing struct{ ID string }

func MakeThing(in In) *Thing { return &Thing{ID: in.ID} }

var X = MakeThing(In{ID: "x"})
