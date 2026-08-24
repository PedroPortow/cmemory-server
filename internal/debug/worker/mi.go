package worker

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
)

var warner = slog.New(slog.NewTextHandler(os.Stderr, nil))

func warn(msg string, args ...any) { warner.Warn(msg, args...) }

type miMap map[string]any

func (mapping miMap) str(key string) string {
	value, _ := mapping[key].(string)
	return value
}

func (mapping miMap) sub(key string) miMap {
	value, _ := mapping[key].(map[string]any)
	return miMap(value)
}

func (runtime *Runtime) send(command string, args ...string) (miMap, error) {
	result, err := runtime.gdb.CheckedSend(command, args...)
	payload := miMap(result).sub("payload")
	return payload, err
}

func gdbLine(value any) (int, error) {
	switch typed := value.(type) {
	case string:
		if typed == "" {
			return 0, nil
		}
		line, err := strconv.Atoi(typed)
		if err != nil {
			return 0, fmt.Errorf("parse gdb line %q: %w", typed, err)
		}
		return line, nil
	case float64:
		return int(typed), nil
	case int:
		return typed, nil
	case nil:
		return 0, nil
	default:
		return 0, fmt.Errorf("unexpected gdb line type %T", value)
	}
}
