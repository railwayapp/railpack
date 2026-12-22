package buildkit

import (
	"context"
	"io"

	"github.com/charmbracelet/log"
	"github.com/moby/buildkit/client"
	"github.com/moby/buildkit/util/progress/progressui"
)

func startProgress(ctx context.Context, out io.Writer, mode string) (chan *client.SolveStatus, <-chan struct{}, error) {
	progressMode := progressui.AutoMode
	switch mode {
	case "plain":
		progressMode = progressui.PlainMode
	case "tty":
		progressMode = progressui.TtyMode
	}

	display, err := progressui.NewDisplay(out, progressMode)
	if err != nil {
		return nil, nil, err
	}

	ch := make(chan *client.SolveStatus)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, err := display.UpdateFrom(ctx, ch); err != nil && ctx.Err() == nil {
			log.Error("failed to update progress display", "error", err)
		}

		// Solve waits for status sends on a separate context before closing ch
		for range ch {
		}
	}()
	return ch, done, nil
}
