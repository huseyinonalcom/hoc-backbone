package restricted

type Gate struct{}

func (Gate) Restricted() {}

var Target = Gate{}
