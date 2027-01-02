package provider

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestUnitRememberChannel(t *testing.T) {
	t.Run("adds a channel without touching the snapshot readers hold", func(t *testing.T) {
		ap := NewWithClient("stdio", nil, zap.NewNop())
		ap.RememberChannel(Channel{ID: "C1", Name: "#general"})
		before := ap.ProvideChannelsMaps()

		ap.RememberChannel(Channel{ID: "D1", Name: "@bob", IsIM: true, User: "U2"})

		after := ap.ProvideChannelsMaps()
		assert.Equal(t, "D1", after.ChannelsInv["@bob"])
		assert.Equal(t, "U2", after.Channels["D1"].User)
		assert.Equal(t, "C1", after.ChannelsInv["#general"])
		assert.NotContains(t, before.Channels, "D1")
		assert.NotContains(t, before.ChannelsInv, "@bob")
	})

	t.Run("a channel without a name gets no name entry", func(t *testing.T) {
		ap := NewWithClient("stdio", nil, zap.NewNop())
		ap.RememberChannel(Channel{ID: "G1", IsMpIM: true})
		assert.Contains(t, ap.ProvideChannelsMaps().Channels, "G1")
		assert.Empty(t, ap.ProvideChannelsMaps().ChannelsInv)
	})

	t.Run("works on a provider with no snapshot yet", func(t *testing.T) {
		ap := &ApiProvider{}
		ap.RememberChannel(Channel{ID: "D1", Name: "@bob"})
		require.NotNil(t, ap.ProvideChannelsMaps())
		assert.Equal(t, "D1", ap.ProvideChannelsMaps().ChannelsInv["@bob"])
	})

	t.Run("concurrent calls keep every channel", func(t *testing.T) {
		ap := NewWithClient("stdio", nil, zap.NewNop())
		var wg sync.WaitGroup
		for _, id := range []string{"D1", "D2", "D3", "D4", "D5", "D6", "D7", "D8"} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ap.RememberChannel(Channel{ID: id, Name: "@" + id})
			}()
		}
		wg.Wait()
		assert.Len(t, ap.ProvideChannelsMaps().Channels, 8)
		assert.Len(t, ap.ProvideChannelsMaps().ChannelsInv, 8)
	})
}

func TestUnitNewWithClientIsReady(t *testing.T) {
	ap := NewWithClient("stdio", nil, zap.NewNop())
	ready, err := ap.IsReady()
	assert.True(t, ready)
	assert.NoError(t, err)
	assert.NotNil(t, ap.ProvideUsersMap())
}
