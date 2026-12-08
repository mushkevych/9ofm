//go:build !plan9

package commander

func (app *Application) addNamespaceHeader() {}

func RunNamespaceHelper(_ []string) bool { return false }
