/*
Copyright 2026 The Misogynetes Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// Command misogynectl is kubectl that behaves exactly the way misogynists
// think women behave. It is a punishment for them.
//
// It never runs anything other than the command it was given: it either
// runs it or, in a mood, refuses. Exit codes are honest. It only acts up for
// a person at a terminal; in pipes and scripts it is plain kubectl.
package main

import (
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 && args[0] == watchCommand {
		return watchMain(args[1:])
	}
	if !actsUp() {
		if os.Getenv("MISOGYNETES") == "off" {
			stopWatchers(filepath.Dir(statePathFor())) // silently: off is off
		}
		kubectl, err := resolveKubectl()
		if err != nil {
			return wrapperError(err)
		}
		return passthrough(kubectl, args)
	}

	seed := time.Now().UnixNano()
	if s, err := strconv.ParseInt(os.Getenv("MISOGYNETES_SEED"), 10, 64); err == nil {
		seed = s
	}
	r := rand.New(rand.NewSource(seed))
	statePath := statePathFor()
	now := clock()
	own, rest := ownCommand(args)
	line := args // the words that say which context this is about
	if own != "" {
		line = rest
	}
	config := loadKubeconfig(line)
	c := &Cluster{Rand: r, Now: now, Day: -1, Context: config.CurrentContext}
	if typed := flagValue(line, "--context"); typed != "" {
		c.Context = typed
	}
	if flagValue(line, "--server", "-s", "--cluster") != "" {
		c.Context = "" // another server than the context's: she cannot name it
	}
	c.Known = config.has(c.Context)
	if d, err := strconv.Atoi(os.Getenv("MISOGYNETES_DAY")); err == nil {
		c.Day = d
	}
	// update runs one step of her reasoning on the freshest state, under a
	// lock. The lock is never held while kubectl runs.
	update := func(step func()) {
		Update(statePath, now, r, func(s *State) {
			c.State = s
			step()
		})
	}

	if own == "about" {
		fmt.Println(asInvoked(about, invokedAs))
		return 0
	} else if own == "gift" {
		return gift(c, rest, config, update)
	} else if own != "" {
		var lines []string
		update(func() {
			switch own {
			case "sorry":
				if len(rest) > 0 && rest[0] == "for" {
					rest = rest[1:]
				}
				lines = c.Sorry(strings.Join(rest, " "))
			case "what", "whats-wrong", "what's":
				lines = c.What()
			case "flowers":
				lines = c.Flowers()
			case "aga":
				lines = c.Aga()
			case "leave-me-alone":
				lines = c.LeaveMeAlone()
			case "come-back":
				lines = c.ComeBack()
			case "who":
				lines = c.Who()
			case "remember":
				lines = c.Remember()
			case "forgive-me":
				lines = c.ForgiveMe()
			}
			if own == "sorry" || own == "flowers" {
				lines = append(lines, c.Remind()...)
			}
		})
		if own == "leave-me-alone" {
			stopWatchers(filepath.Dir(statePath))
		}
		say(lines)
		return 0
	}

	kubectl, err := resolveKubectl()
	if err != nil {
		return wrapperError(err)
	}
	var plan Plan
	leftAlone := false
	update(func() {
		plan, leftAlone = c.Before(args), c.State.LeftAlone
		if plan.Run {
			c.noteMine(args)
			c.visit(args)
		}
	})
	say(plan.Say)
	if !leftAlone && terminal(os.Stdout) && terminal(os.Stderr) {
		ensureWatcher(args, filepath.Dir(statePath))
	}
	if !plan.Run {
		if plan.Code != 0 {
			return plan.Code
		}
		return 1
	}

	cmd := kubectlCommand(kubectl, args)
	var output *seen
	deleting, restarting := Verb(args) == "delete", commandOf(args) == "rollout restart"
	if listens(args) || deleting || restarting {
		// She reads along: every byte still goes to the terminal as it
		// comes, and she only reads the output of the command you typed.
		output = &seen{}
		cmd.Stdout = io.MultiWriter(os.Stdout, output)
	}
	var waiting *follower
	look := Rollout{Context: c.Context, Args: args, Run: kubectlRunner(kubectl, foregroundCall, maxCallOutput)}
	if commandOf(args) == "rollout status" && !wantsHelp(args) {
		waiting = c.follow(look)
		waiting.start()
	}
	code, err := runKubectl(cmd, args, func(stderr string) {
		var lines []string
		update(func() {
			lines = c.Failed(args, stderr)
			c.Gone(notFound(args, stderr))
		})
		say(lines)
	})
	if waiting != nil && waiting.finish(code, waits(args)) {
		update(func() { c.State.Restart = nil })
	}
	if err != nil {
		return wrapperError(err)
	}
	if deleting {
		// What kubectl says it deleted, even when it failed half-way;
		// the names typed count once it succeeded.
		deleted := deletedInOutput(args, output.String())
		gone := deleted
		if code == 0 && !dryRun(args) {
			gone = append(gone[:len(gone):len(gone)], deletedObjects(args)...)
		}
		if len(gone) > 0 {
			update(func() {
				c.noteDeleted(deleted) // only what kubectl says it deleted
				if orphans(args) {
					c.Gone(gone)
				} else {
					c.GoneWithDependents(gone)
				}
			})
		}
	}
	if restarting {
		restarted := restartedInOutput(args, output.String())
		update(func() { c.noteRestart(restarted) })
		say(almostReadyAll(look, restarted))
	}
	if output != nil && code == 0 && !deleting && !restarting {
		var lines []string
		update(func() {
			c.Listed(listed(args, output.String(), maxSeen))
			lines = c.Observe(args, output.String())
		})
		say(lines)
	}
	return code
}

// gift answers "misogynectl gift". She reads the cluster only when she has
// been asked often enough, and says so with exit code 1 when she could not.
func gift(c *Cluster, args []string, config kubeconfig, update func(func())) int {
	ns, all, unknown := giftFlags(args)
	if unknown != "" {
		return wrapperError(errors.New(unknown))
	}
	var lines []string
	ready := false
	update(func() { lines, ready = c.AskGift() })
	if !ready {
		say(lines)
		return 0
	}
	if c.Context == "" {
		return wrapperError(errors.New("no context to look at: the kubeconfig has no current context"))
	}
	if !c.Known {
		return wrapperError(fmt.Errorf("the kubeconfig has no context %q", c.Context))
	}
	kubectl, err := resolveKubectl()
	if err != nil {
		return wrapperError(err)
	}
	g := GiftList{Context: c.Context, Kubeconfig: flagValue(args, "--kubeconfig"), Namespace: ns, All: all,
		Now: time.Now(), Run: kubectlRunner(kubectl, foregroundCall, maxGiftOutput), Dial: servingCertEnd}
	g.Endpoint, _ = config.endpoint(c.Context)
	wishes := g.Collect()
	say(wishes.Lines())
	if wishes.APIError != "" {
		return 1
	}
	update(c.giftTold)
	return 0
}

// clock is the time she goes by. MISOGYNETES_NOW moves it, for tests: a
// year is a long time to wait for an anniversary.
func clock() time.Time {
	if t, err := time.Parse(time.RFC3339, os.Getenv("MISOGYNETES_NOW")); err == nil {
		return t
	}
	return time.Now()
}

// wantsHelp reports a command that only prints kubectl's help.
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

// runKubectl runs kubectl and returns its exit code. For a quick command it
// keeps a failure's stderr back and hands it to failed instead.
func runKubectl(cmd *exec.Cmd, args []string, failed func(stderr string)) (int, error) {
	if !holdsStderr(args) {
		// Interactive or long-running: its stderr is part of the
		// conversation (prompts, watch warnings), so nothing is hidden.
		return execute(cmd)
	}

	held := &holdBack{}
	cmd.Stderr = held
	timer := time.AfterFunc(holdTime(), func() { held.release(os.Stderr) })
	code, err := execute(cmd)
	timer.Stop()
	stderr, hidden := held.kept()
	if err != nil || code == 0 || !hidden {
		held.release(os.Stderr) // warnings, and anything already on its way
		return code, err
	}
	failed(stderr)
	fmt.Fprintf(os.Stderr, asInvoked(hiddenHint, invokedAs)+"\n", code)
	return code, nil
}

// ownCommand reports her own command (sorry, what, whats-wrong, flowers,
// aga and its synonyms, about), which counts only as the very first word.
// Anywhere else it is a kubectl argument: "--as what get pods" is kubectl's
// business.
func ownCommand(args []string) (string, []string) {
	if len(args) == 0 {
		return "", nil
	}
	switch args[0] {
	case "sorry", "what", "whats-wrong", "what's", "flowers", "about", "leave-me-alone", "come-back", "who",
		"gift", "remember", "forgive-me":
		return args[0], args[1:]
	case "aga", "ага", "угу", "uh-huh", "mhm", "aha", "yeah":
		return "aga", args[1:]
	}
	return "", nil
}

// statePathFor is where her memory lives, or "" when there is nowhere.
func statePathFor() string {
	if dir, err := os.UserCacheDir(); err == nil {
		return filepath.Join(dir, "misogynetes", "state.json")
	}
	return ""
}

func say(lines []string) {
	for _, l := range lines {
		fmt.Fprintf(os.Stderr, "\033[35m%s\033[0m\n", asInvoked(l, invokedAs))
	}
}

// actsUp: MISOGYNETES=off makes her plain kubectl, MISOGYNETES=always makes
// her act up even into a pipe; otherwise only a person at a terminal gets it,
// with both stdout and stderr on it: "misogynectl get pods | grep x" is a
// script, and a script gets plain kubectl.
func actsUp() bool {
	switch os.Getenv("MISOGYNETES") {
	case "off":
		return false
	case "always":
		return true
	}
	return terminal(os.Stdout) && terminal(os.Stderr)
}

// terminal reports a real terminal. A character device is not enough:
// /dev/null is one too, and "2>/dev/null" is a script, not a person.
func terminal(f *os.File) bool {
	return term.IsTerminal(int(f.Fd()))
}

func passthrough(kubectl string, args []string) int {
	code, err := execute(kubectlCommand(kubectl, args))
	if err != nil {
		return wrapperError(err)
	}
	return code
}
