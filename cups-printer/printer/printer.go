package printer

import (
	"context"
	"fmt"
	"strings"

	"cups-printer/assemble"
	"cups-printer/job"
	"cups-printer/render"
	"cups-printer/transport"

	drivers "cups-drivers"
	_ "cups-drivers/models"
)

// Print renders the job XML and sends the payload to the configured destination.
// The end of ctx stops a TCP or CUPS send, and its deadline replaces the default write limit.
// Rendering is not interrupted, but nothing is sent if ctx ends before it does.
// On failure, transport.MaybeSent tells whether the printer may have received the job.
func Print(ctx context.Context, j job.Job) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("printer: %w", err)
	}

	model := strings.ToLower(strings.TrimSpace(j.Model))
	if model == "" {
		model = "generic"
	}
	drv, err := drivers.Get(model)
	if err != nil {
		return err
	}

	if len(j.XML) == 0 {
		return fmt.Errorf("printer: empty template xml")
	}
	if strings.TrimSpace(j.Dest) == "" {
		return fmt.Errorf("printer: destination is required")
	}

	feedInBody := 0
	body, err := render.Render(j.XML, render.Options{
		Driver:    drv,
		AssetsDir: j.Assets,
		DPI:       j.DPI,
		FeedLines: feedInBody,
		PaperMm:   j.PaperMm,
		Warn:      j.Warn,
	})
	if err != nil {
		return err
	}

	feed := max(j.Feed, 0)
	payload := assemble.Payload(body, drv, assemble.Options{
		Feed:       feed,
		Cut:        j.Cut,
		PartialCut: j.PartialCut,
		Beep:       j.Beep,
		Drawer:     j.Drawer,
		DrawerPin:  j.DrawerPin,
	})

	t, err := transport.Parse(j.Dest)
	if err != nil {
		return err
	}
	if err := t.Send(ctx, payload); err != nil {
		return fmt.Errorf("printer: send to %s: %w", t.String(), err)
	}
	return nil
}
