package tokens

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFileTokenSource_IgnoresLineBreak(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token")
	require.NoError(t, os.WriteFile(path, []byte("hvs.token\n"), 0o600))

	token, err := NewFileTokenSource(path).GetToken()

	require.NoError(t, err)
	assert.Equal(t, "hvs.token", token)
}
