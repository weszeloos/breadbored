package audio_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/weszeloos/breadbored/internal/catalog"
	clientaudio "github.com/weszeloos/breadbored/internal/client/audio"
	"github.com/weszeloos/breadbored/internal/session"
	ebitaudio "github.com/weszeloos/sprocketry/pkg/ebitkit/audio"
)

func TestLabControllerRespondsToSessionEvents(t *testing.T) {
	t.Parallel()

	sess, err := session.New(session.Config{ID: "audio-test", FixedDT: time.Second})
	require.NoError(t, err)

	ctrl, err := clientaudio.NewLabController(sess, ebitaudio.Config{Seed: 7})
	require.NoError(t, err)
	defer ctrl.Close()

	assert.InDelta(t, 1.0, ctrl.Mixer().AmbientWeight("breadboard_quiet"), 1e-9)

	// Jump forward to earn credits and trigger purchase + tool + certify events.
	_, err = sess.JumpHours(60*time.Second, 100)
	require.NoError(t, err)

	require.NoError(t, sess.BuyPart("xtal_osc", 1))
	assert.Positive(t, ctrl.Mixer().ActiveVoices())

	require.NoError(t, sess.UnlockTool(catalog.ToolMultimeter))

	_, err = sess.JumpHours(30*time.Second, 100)
	require.NoError(t, err)

	_, err = sess.CertifyEpoch()
	require.NoError(t, err)

	ctrl.Update(2 * time.Second)
	assert.Equal(t, 0, ctrl.Mixer().ActiveVoices())
}
