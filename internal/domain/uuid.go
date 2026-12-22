package domain

import (
	"regexp"
	"strings"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

// IsUUID проверяет формат UUID, принятый в API.
func IsUUID(value string) bool { return uuidPattern.MatchString(strings.TrimSpace(value)) }
