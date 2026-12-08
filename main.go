// Copyright © 2020 Bohdan Mushkevych
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

package main

import (
	"flag"
	"fmt"
	"io/ioutil"
	"os"

	tview "codeberg.org/tslocum/cview"
	"github.com/mushkevych/9ofm/commander"
	"github.com/mushkevych/9ofm/commander/system"
	log "github.com/sirupsen/logrus"
)

var (
	flgVersion bool
	alphaRoot  = "/"
	betaRoot   = "/"

	sha1ver   string // sha1 revision used to build the program
	buildTime string // when the executable was built
)

func initLogging() {
	var logFileObj *os.File
	var err error

	if system.Config.GetBool("log.enabled") {
		logFileObj, err = os.OpenFile(system.Config.GetString("log.path"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0644)
		log.SetOutput(logFileObj)
	} else {
		log.SetOutput(ioutil.Discard)
	}

	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
	}

	Formatter := new(log.TextFormatter)
	Formatter.DisableTimestamp = true
	log.SetFormatter(Formatter)

	level, err := log.ParseLevel(system.Config.GetString("log.level"))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}

	log.SetLevel(level)
	log.Debug("Starting 9ofm...")
}

// Run is the UI entrypoint.
func Run() error {
	tviewApp := tview.NewApplication()
	if err := configureTerminal(tviewApp); err != nil {
		return err
	}
	if err := tviewApp.Init(); err != nil {
		return err
	}
	screen := tviewApp.GetScreen()
	started := false
	defer func() {
		if !started {
			screen.Fini()
		}
	}()
	application, err := commander.NewApplication(tviewApp, alphaRoot, betaRoot)
	if err != nil {
		return err
	}
	defer application.Close()
	if err := application.Render(); err != nil {
		return err
	}
	started = true
	if err := application.Run(); err != nil {
		log.Error("main loop error: ", err)
		return err
	}
	return nil
}

func start(events system.EventChannel) {
	var err error
	defer close(events)

	err = Run()
	if err != nil {
		events.ExitWithError(err)
		return
	}
}

func main() {
	if commander.RunNamespaceHelper(os.Args[1:]) {
		return
	}
	flag.BoolVar(&flgVersion, "version", false, "Version of the 9ofm")
	flag.StringVar(&alphaRoot, "a", "/", "Starting path for panel A")
	flag.StringVar(&betaRoot, "b", "/", "Starting path for panel B")
	flag.Parse()

	if flgVersion {
		fmt.Printf("Build on %s from sha1 %s\n", buildTime, sha1ver)
		os.Exit(0)
	}
	if flag.NArg() > 1 {
		fmt.Fprintln(os.Stderr, "usage: 9ofm [-a path] [-b path] [starting_path]")
		os.Exit(2)
	}
	if flag.NArg() == 1 {
		left, right := flag.Arg(0), flag.Arg(0)
		flag.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "a":
				left = alphaRoot
			case "b":
				right = betaRoot
			}
		})
		alphaRoot, betaRoot = left, right
	}
	initLogging()

	messageBus := system.NewEventChannel()
	go start(messageBus)

	exitCode := system.MainEventLoop(messageBus)
	os.Exit(exitCode)
}
