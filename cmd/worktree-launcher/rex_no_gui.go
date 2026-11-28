//go:build !rex_gui

package main

import "errors"

func runRexPanel(_ rexPanelOptions) error {
	return errors.New("The Rex graphical panel requires a helper built with --rex-graphical. Use Worktree Launcher: Launch… or reinstall the Rex launcher.")
}
