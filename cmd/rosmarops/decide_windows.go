//go:build windows

package main

import (
	"io"
	"log/slog"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
)

// decideWindowAvailable: on Windows the links open the confirmation window.
func decideWindowAvailable() bool { return true }

// runDecideWindow shows the confirmation window, or, for a link it opens
// nothing for, the window that says why. The link's console goes first,
// as the «Scan my network» link's does. «Check it now» ends this window and
// opens the start window, reviewing.
func runDecideWindow(cat catalog.Catalog, d *decision, r *decideRefusal) {
	leaveOwnConsole()
	var first startView
	if r != nil {
		first = refusalView(cat, *r)
	} else {
		first = d.confirmView()
	}
	ui, err := newPSStartUI(first)
	if err == nil && !ui.waitShown(startShowLimit) {
		err = errStartNotShown
	}
	if err != nil {
		slog.Info("confirmation: the window did not open", "err", err)
		startUnavailable(cat.Text("start.unavailable", nil))
		return
	}
	defer ui.close()
	if r != nil {
		for ev := range ui.events() {
			if ev == "closed" || ev == "press "+decideBtnClose {
				return
			}
		}
		return
	}
	h := &decideHost{d: d, ui: &firstRendered{startUI: ui}, now: time.Now, checkNow: func() {
		slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
		runStartWindowWith(true)
	}}
	h.run()
}

// refusalView is the window for a link it opens nothing for.
func refusalView(cat catalog.Catalog, r decideRefusal) startView {
	return startView{
		Bar: -1, Title: cat.Text("start.title", nil), Lines: []string{cat.Text(r.key, r.params)},
		Secondary: []startButton{button(cat, decideBtnClose, "network.window.close", nil)},
	}
}
