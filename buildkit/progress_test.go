package buildkit

import (
	"bytes"
	"context"
	"io"
	"testing"
	"testing/synctest"
	"time"

	"github.com/moby/buildkit/client"
	"github.com/stretchr/testify/require"
)

func TestProgressDrainsLateStatusesAfterCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var out bytes.Buffer
		ch, done, err := startProgress(ctx, &out, "plain")
		require.NoError(t, err)

		ch <- &client.SolveStatus{}
		cancel()
		// let the renderer observe cancellation before the final status arrives
		synctest.Wait()
		ch <- completedProgressStatus()
		synctest.Wait()
		select {
		case <-done:
			t.Fatal("progress finished before Solve closed the channel")
		default:
		}

		close(ch)
		<-done
		require.NotContains(t, out.String(), "export sample")
	})
}

func TestProgressRejectsTTYOnNonTerminal(t *testing.T) {
	ch, done, err := startProgress(t.Context(), io.Discard, "tty")
	if err == nil {
		close(ch)
		<-done
	}
	require.Error(t, err)
}

func TestProgressFinishesOnChannelClose(t *testing.T) {
	for _, mode := range []string{"plain", "auto", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			var out bytes.Buffer
			ch, done, err := startProgress(t.Context(), &out, mode)
			require.NoError(t, err)

			ch <- completedProgressStatus()
			close(ch)
			<-done

			require.Contains(t, out.String(), "export sample")
		})
	}
}

func completedProgressStatus() *client.SolveStatus {
	now := time.Now()
	vertex := &client.Vertex{
		Name:      "export sample",
		Digest:    "sha256:abc",
		Started:   &now,
		Completed: &now,
	}
	return &client.SolveStatus{Vertexes: []*client.Vertex{vertex}}
}
