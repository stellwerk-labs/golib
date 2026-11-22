package hmessaging

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"
)

const NativeRunnerTokenPrefix = "0-"
const NativeMessageIDPrefix = "stellwerk-native-v1:"

var canonicalNativeUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// NativeRunnerToken is disjoint from supported letter-starting legacy Runner IDs.
func NativeRunnerToken(runnerUUID string) (string, error) {
	if !canonicalNativeUUID.MatchString(runnerUUID) || runnerUUID == "00000000-0000-0000-0000-000000000000" {
		return "", errors.New("native runner UUID is invalid")
	}
	return NativeRunnerTokenPrefix + runnerUUID, nil
}

// NativeMessageID scopes stream-wide deduplication without changing inner IDs.
func NativeMessageID(org, token, direction, kind, innerID string) (string, error) {
	expected, err := NativeRunnerToken(strings.TrimPrefix(token, NativeRunnerTokenPrefix))
	if err != nil || token != expected || len(org) > 128 || ValidateSubjectToken("organization", org) != nil || (direction != "commands" && direction != "events") || len(kind) > 128 || ValidateSubjectToken("message type", kind) != nil || len(innerID) > 512 || strings.TrimSpace(innerID) == "" || !utf8.ValidString(innerID) {
		return "", errors.New("native message identity is invalid")
	}
	// The fixed tuple preserves separators and original identity bytes unambiguously.
	encoded, _ := json.Marshal([5]string{org, token, direction, kind, innerID})
	digest := sha256.Sum256(encoded)
	return NativeMessageIDPrefix + hex.EncodeToString(digest[:]), nil
}
