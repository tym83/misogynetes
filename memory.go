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

package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// She remembers everything you deleted through her, with dates. The dates
// are exact, because that is the one part of the stereotype that is useful:
// "when did we delete that deployment?" has an answer. She keeps the kind,
// the name, the context and the time, and nothing else.

const (
	// keepDeletions is how long she remembers one: long enough for the
	// anniversary.
	keepDeletions = 400 * 24 * time.Hour
	maxDeletions  = 500
	// recallGap is the least time between two unprompted recollections.
	recallGap = 10 * time.Minute
)

// Deletion is something you deleted.
type Deletion struct {
	Kind    string    `json:"kind"`
	Name    string    `json:"name"`
	Context string    `json:"context,omitempty"`
	At      time.Time `json:"at"`
}

func (d Deletion) String() string {
	s := d.Kind + "/" + d.Name
	if d.Context != "" {
		s += " (" + nick(d.Context) + ")"
	}
	return s
}

// noteDeleted remembers what kubectl said it deleted.
func (c *Cluster) noteDeleted(objects []string) {
	seen := map[string]bool{}
	for _, o := range objects {
		if seen[o] {
			continue
		}
		seen[o] = true
		_, kind, name := splitObject(o)
		c.State.Deletions = append(c.State.Deletions, Deletion{Kind: kind, Name: name, Context: c.Context, At: c.Now})
	}
	c.expireDeletions()
}

// expireDeletions drops what is older than keepDeletions, and the oldest
// ones past maxDeletions.
func (c *Cluster) expireDeletions() {
	var kept []Deletion
	for _, d := range c.State.Deletions {
		if c.Now.Sub(d.At) < keepDeletions {
			kept = append(kept, d)
		}
	}
	if over := len(kept) - maxDeletions; over > 0 {
		kept = kept[over:]
	}
	c.State.Deletions = kept
}

// recall is what the past has to do with this command: an anniversary, once
// a day; the same object deleted before, always; or, now and then, any other
// deletion when you are changing something again.
func (c *Cluster) recall(args []string) []string {
	c.expireDeletions()
	if len(c.State.Deletions) == 0 {
		return nil
	}
	var lines []string
	if d, span, ok := c.anniversary(); ok && !c.today(c.State.AnniversaryAt) {
		c.State.AnniversaryAt = c.nowPtr()
		lines = append(lines, strings.NewReplacer("{span}", span, "{obj}", d.String()).Replace(c.pick(anniversaryLines)))
	}
	if !fixing(args) || dryRun(args) {
		return lines
	}
	say := func(table []string, d Deletion) []string {
		c.State.RecalledAt = c.nowPtr()
		return append(lines, strings.NewReplacer("{obj}", d.String(), "{when}", c.date(d.At)).Replace(c.pick(table)))
	}
	if d, ok := c.deletedBefore(deletedObjects(args)); ok {
		return say(againLines, d)
	}
	if at := c.State.RecalledAt; at != nil && c.recent(*at, recallGap) {
		return lines
	}
	var old []Deletion // today's are too fresh to throw in your face
	for _, d := range c.State.Deletions {
		if at := d.At; !c.today(&at) {
			old = append(old, d)
		}
	}
	if len(old) == 0 || c.Rand.Intn(3) != 0 {
		return lines
	}
	return say(recallLines, old[c.Rand.Intn(len(old))])
}

// deletedBefore is the latest time one of these objects was deleted in this
// context.
func (c *Cluster) deletedBefore(objects []string) (Deletion, bool) {
	for i := len(c.State.Deletions) - 1; i >= 0; i-- {
		d := c.State.Deletions[i]
		if d.Context != c.Context {
			continue
		}
		for _, o := range objects {
			if _, kind, name := splitObject(o); kind == d.Kind && name == d.Name {
				return d, true
			}
		}
	}
	return Deletion{}, false
}

// anniversary is the deletion with the longest round anniversary today: one,
// three or six months, or whole years, to the day.
func (c *Cluster) anniversary() (Deletion, string, bool) {
	var best Deletion
	most := 0
	now := c.Now.Local()
	for _, d := range c.State.Deletions {
		at := d.At.Local()
		months := (now.Year()-at.Year())*12 + int(now.Month()) - int(at.Month())
		if at.Day() != now.Day() || months <= most {
			continue
		}
		if months == 1 || months == 3 || months == 6 || months%12 == 0 {
			best, most = d, months
		}
	}
	switch {
	case most == 0:
		return best, "", false
	case most == 1:
		return best, "A month", true
	case most < 12:
		return best, fmt.Sprintf("%d months", most), true
	case most == 12:
		return best, "A year", true
	}
	return best, fmt.Sprintf("%d years", most/12), true
}

// today reports a time on the current calendar day.
func (c *Cluster) today(t *time.Time) bool {
	if t == nil {
		return false
	}
	return t.Local().Format(time.DateOnly) == c.Now.Local().Format(time.DateOnly)
}

// date is an exact date, the way she remembers it.
func (c *Cluster) date(t time.Time) string {
	switch at := t.Local(); {
	case c.today(&t):
		return "today at " + at.Format("15:04")
	case at.Year() == c.Now.Local().Year():
		return at.Format("January 2 at 15:04")
	default:
		return at.Format("January 2, 2006 at 15:04")
	}
}

// Remember is everything she holds against you, in full.
func (c *Cluster) Remember() []string {
	c.expireDeletions()
	var lines []string
	if len(c.State.Deletions) == 0 {
		lines = []string{nothingToRemember}
	} else {
		lines = []string{rememberHead}
		all := append([]Deletion(nil), c.State.Deletions...)
		sort.SliceStable(all, func(i, j int) bool { return all[i].At.Before(all[j].At) })
		for _, d := range all {
			lines = append(lines, fmt.Sprintf("  • %s: %s", d.At.Local().Format("2006-01-02 15:04:05 MST"), d))
		}
	}
	if at := c.State.AskedToForget; at != nil {
		lines = append(lines, fmt.Sprintf(rememberAsked, c.date(*at)))
	}
	return lines
}

// ForgiveMe erases every deletion she remembers. She says she will remember
// that you asked, and that date is the only thing she keeps.
func (c *Cluster) ForgiveMe() []string {
	n := len(c.State.Deletions)
	before := c.State.AskedToForget
	c.State.Deletions, c.State.RecalledAt, c.State.AnniversaryAt = nil, nil, nil
	c.State.AskedToForget = c.nowPtr()
	var lines []string
	switch {
	case before != nil:
		lines = append(lines, fmt.Sprintf(forgiveAgain, c.date(*before)))
	case n == 0:
		lines = append(lines, forgiveNothing)
	default:
		lines = append(lines, forgiven)
	}
	return append(lines, fmt.Sprintf(forgivenHint, plural(n, "deletion"), c.date(c.Now)))
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// dryRun reports a command that only pretends.
func dryRun(args []string) bool {
	for _, a := range args {
		if a == "--" {
			break
		}
		// Since kubectl 1.18 the value comes only after "=".
		if name, value, _ := strings.Cut(a, "="); name == "--dry-run" && value != "none" && value != "false" {
			return true
		}
	}
	return false
}
