package debugger

import "context"

type Debugger interface {
	// comandos de execucao
	Start(binaryPath string) error
	StepOver(ctx context.Context) error
	StepInto(ctx context.Context) error
	StepOut(ctx context.Context) error
	Continue(ctx context.Context) error
}
