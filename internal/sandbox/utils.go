package sandbox

import (
	"regexp"
)

var invalidContainerNameChars = regexp.MustCompile(`[^a-zA-Z0-9_.-]+`)
