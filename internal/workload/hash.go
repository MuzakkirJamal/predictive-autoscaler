package workload

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

const TraceDefinitionVersion = "builtin-v1"

func HashPattern(pattern []float64) (string, error) {
	encoded, err := json.Marshal(pattern)
	if err != nil {
		return "", fmt.Errorf("encode trace pattern for hashing: %w", err)
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:]), nil
}
