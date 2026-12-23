package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
)

var unitName = regexp.MustCompile(`^mihomo-5gpn@[A-Za-z0-9_-]+\.service$`)

func main() {
	if len(os.Args) != 3 {
		fail("usage: mihomo-5gpn-helper <enable-start|disable-stop|try-restart> <unit>")
	}
	op := os.Args[1]
	unit := os.Args[2]
	if !unitName.MatchString(unit) {
		fail("invalid Mihomo unit")
	}
	var args []string
	switch op {
	case "enable-start":
		args = []string{"enable", "--now", unit}
	case "disable-stop":
		args = []string{"disable", "--now", unit}
	case "try-restart":
		args = []string{"try-restart", unit}
	default:
		fail("invalid Mihomo operation")
	}
	cmd := exec.Command("/bin/systemctl", args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		fail(err.Error())
	}
}

func fail(message string) {
	fmt.Fprintln(os.Stderr, message)
	os.Exit(2)
}
