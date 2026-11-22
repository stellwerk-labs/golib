package hmessaging

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNativeRunnerTokenIsCanonicalAndDisjoint(t *testing.T) {
	id := "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	token, err := NativeRunnerToken(id)
	require.NoError(t, err)
	require.Equal(t, "0-"+id, token)
	require.NoError(t, ValidateSubjectToken("native token", token))
	require.NoError(t, ValidateSubjectToken("legacy UUID-shaped slug", id))
	for _, invalid := range []string{"", "00000000-0000-0000-0000-000000000000", strings.ToUpper(id), strings.ReplaceAll(id, "-", ""), "0-" + id, "PRIVATE_NATIVE_ID_CANARY"} {
		_, err = NativeRunnerToken(invalid)
		require.Error(t, err)
		require.NotContains(t, err.Error(), "PRIVATE_NATIVE_ID_CANARY")
	}
}

func TestNativeMessageIDScopesEveryIdentityComponent(t *testing.T) {
	token, err := NativeRunnerToken("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	require.NoError(t, err)
	fields := [5]string{"org", token, "events", "deployment-result", "same-id"}
	first, err := NativeMessageID(fields[0], fields[1], fields[2], fields[3], fields[4])
	require.NoError(t, err)
	require.Equal(t, "stellwerk-native-v1:a682d13db12c26ddff7ac4efbbe1a3df1029d6c23c61907b42d800faa0e059a5", first)
	again, err := NativeMessageID(fields[0], fields[1], fields[2], fields[3], fields[4])
	require.NoError(t, err)
	require.Equal(t, first, again)
	for i, other := range []string{"other-org", "0-bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "commands", "rollout-progress", " same-id"} {
		changed := fields
		changed[i] = other
		id, changeErr := NativeMessageID(changed[0], changed[1], changed[2], changed[3], changed[4])
		require.NoError(t, changeErr)
		require.NotEqual(t, first, id)
	}
	for i, invalid := range []string{strings.Repeat("a", 129), "0-not-a-uuid", "PRIVATE_DIRECTION_CANARY", "bad.type", strings.Repeat("x", 513)} {
		changed := fields
		changed[i] = invalid
		_, err = NativeMessageID(changed[0], changed[1], changed[2], changed[3], changed[4])
		require.Error(t, err)
		require.NotContains(t, err.Error(), invalid)
	}
	for _, invalid := range []string{" ", string([]byte{0xff})} {
		_, err = NativeMessageID("org", token, "events", "rollout-progress", invalid)
		require.Error(t, err)
	}
}
