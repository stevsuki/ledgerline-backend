package secretbox_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/stevensuki/ledgerline-backend/pkg/secretbox"
)

func TestBox_RoundTrip(t *testing.T) {
	t.Parallel()

	box, err := secretbox.New("a key")
	require.NoError(t, err)

	sealed, err := box.Seal("JBSWY3DPEHPK3PXP")
	require.NoError(t, err)
	assert.NotContains(t, sealed, "JBSWY3DPEHPK3PXP")

	plain, err := box.Open(sealed)
	require.NoError(t, err)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", plain)
}

func TestBox_RejectsOtherKeyAndGarbage(t *testing.T) {
	t.Parallel()

	box, err := secretbox.New("a key")
	require.NoError(t, err)
	other, err := secretbox.New("another key")
	require.NoError(t, err)

	sealed, err := box.Seal("secret")
	require.NoError(t, err)

	_, err = other.Open(sealed)
	require.Error(t, err)

	_, err = box.Open("not base64 !!")
	require.Error(t, err)

	_, err = secretbox.New("")
	require.Error(t, err)
}
