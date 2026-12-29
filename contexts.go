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
	"regexp"
	"strings"
	"time"
)

// "Who is she?" You were in another cluster a moment ago, and now you are
// here. The scene is his; the fact behind it is one people lose clusters
// over: this command goes to a different context than the last one did.

const (
	// whoIsSheGap is the least time between two scenes over plain reads.
	whoIsSheGap = 10 * time.Minute
	// switchFresh is how long after a switch the first change is still
	// worth a warning.
	switchFresh = time.Hour
)

// Visit is the last command that went to a cluster.
type Visit struct {
	Context string    `json:"context"`
	At      time.Time `json:"at"`
}

// Switch is the last time you went from one context to another.
type Switch struct {
	From   string    `json:"from"`
	FromAt time.Time `json:"fromAt"` // your last command there
	To     string    `json:"to"`
	At     time.Time `json:"at"`
	Warned bool      `json:"warned,omitempty"` // a change has run since
}

// clusterVerbs are the kubectl commands that go to a cluster. config,
// completion and the like do not, and a plugin may do anything.
var clusterVerbs = map[string]bool{
	verbGet: true, verbDescribe: true, verbLogs: true, verbEvents: true, "top": true, "wait": true,
	"diff": true, "auth": true, "api-resources": true, "api-versions": true, "explain": true,
	"cluster-info": true, verbRollout: true, "attach": true, "port-forward": true, "proxy": true,
	"certificate": true,
}

// visits reports a command that goes to a cluster.
func visits(args []string) bool {
	if wantsHelp(args) {
		return false
	}
	verb := Verb(args)
	return clusterVerbs[verb] || fixVerbs[verb]
}

// whoIsShe is what she says when this command goes to another context than
// the last one did: at the switch itself, and once more before the first
// command that changes something here.
func (c *Cluster) whoIsShe(args []string) []string {
	if c.Context == "" || !c.Known || !visits(args) {
		return nil
	}
	fix := fixing(args)
	last := c.State.With
	switching := last != nil && last.Context != c.Context
	if switching {
		sw := c.State.Switch
		if sw == nil || sw.From != last.Context || sw.To != c.Context || !sw.FromAt.Equal(last.At) {
			c.State.Switch = &Switch{From: last.Context, FromAt: last.At, To: c.Context, At: c.Now}
		}
	}
	sw := c.State.Switch
	if sw == nil || sw.To != c.Context {
		return nil
	}
	switch {
	case fix && (switching || (!sw.Warned && c.recent(sw.At, switchFresh))):
	case switching && (c.State.WhoIsSheAt == nil || !c.recent(*c.State.WhoIsSheAt, whoIsSheGap)):
	default:
		return nil
	}
	c.State.WhoIsSheAt = c.nowPtr()
	names := strings.NewReplacer("{other}", nick(sw.From), "{here}", nick(sw.To),
		"{when}", c.when(sw.FromAt), "{verb}", commandOf(args))
	hint := switchHint
	switch {
	case fix && switching:
		hint = switchFixHint
	case fix:
		hint = switchLaterHint
	}
	return []string{names.Replace(c.pick(whoIsSheLines)), names.Replace(hint)}
}

// commandOf is the command in a word or two: "delete", "rollout restart".
func commandOf(args []string) string {
	w := Words(args)
	if len(w) > 1 && w[0] == verbRollout {
		return w[0] + " " + w[1]
	}
	return Verb(args)
}

// visit remembers where a command that runs is going.
func (c *Cluster) visit(args []string) {
	if c.Context == "" || !c.Known || !visits(args) {
		return
	}
	c.State.With = &Visit{Context: c.Context, At: c.Now}
	if sw := c.State.Switch; sw != nil && sw.To == c.Context && fixing(args) {
		sw.Warned = true
	}
}

var (
	ipv4        = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
	portSuffix  = regexp.MustCompile(`:\d{2,5}\b`)
	openshiftCx = regexp.MustCompile(`^([^/]+/[^/]+:\d+)/[^/]+$`)
)

// nick is a context's name the way she says it. Some tools put the account,
// the server's address or the user in the name; she leaves those out.
func nick(context string) string {
	if strings.HasPrefix(context, "arn:") {
		context = context[strings.LastIndexAny(context, "/:")+1:]
	}
	if m := openshiftCx.FindStringSubmatch(context); m != nil {
		context = m[1]
	}
	context = portSuffix.ReplaceAllString(ipv4.ReplaceAllString(context, "…"), "")
	if context == "" || looksSecret(context) {
		return "somebody"
	}
	return context
}
