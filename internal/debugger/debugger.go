package debugger

type Debugger interface {
	Step()
	StepInto()
	StepOut()
}
