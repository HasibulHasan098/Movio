//go:build !windows

package ui

// platformInit and viewEvent have nothing to do off Windows: the app ships for Windows only.
func platformInit() {}

func (a *App) viewEvent(ev any) {}

