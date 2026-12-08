//go:build !plan9

package main

import tview "codeberg.org/tslocum/cview"

func configureTerminal(*tview.Application) error {
	return nil
}
