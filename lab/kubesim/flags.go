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

package kubesim

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// flagSet is every flag that was typed, under its long name.
type flagSet map[string][]string

func (f flagSet) get(name, otherwise string) string {
	if v := f[name]; len(v) > 0 {
		return v[len(v)-1]
	}
	return otherwise
}

func (f flagSet) on(name string) bool { return f.get(name, "false") == set }

// set is the value of a flag that was typed without one.
const set = "true"

var shorthands = map[string]string{
	"-n": "--namespace", "-o": "--output", "-l": "--selector", "-f": "--filename", "-A": "--all-namespaces",
	"-c": "--container", "-R": "--recursive", "-s": "--server", "-p": "--previous",
}

// withValue are the flags that take the next word when written without "=".
var withValue = strings.Fields(`--namespace --output --selector --filename --container --server --context --kubeconfig
	--replicas --as --request-timeout --field-selector --raw --tail --since --timeout --field-manager --cluster --user
	--token --image --from-literal --cascade --grace-period --sort-by --revision --to-revision`)

// alone are the flags that stand by themselves.
var alone = strings.Fields(`--all-namespaces --show-managed-fields --all --force --wait --watch --recursive --now --overwrite
	--show-labels --client --previous --dry-run --no-headers --ignore-not-found --help --server-side --insecure-skip-tls-verify`)

// parse splits a command line into words and flags.
func parse(args []string) ([]string, flagSet, error) {
	var words []string
	flags := flagSet{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") || a == "-" {
			words = append(words, a)
			continue
		}
		name, value, hasValue := strings.Cut(a, "=")
		if long, ok := shorthands[name[:min(2, len(name))]]; ok {
			if len(name) > 2 { // -nshop, -ojson
				value, hasValue = strings.TrimPrefix(a, name[:2]), true
			}
			name = long
		}
		switch {
		case slices.Contains(alone, name):
			if !hasValue {
				value = set
			}
		case !slices.Contains(withValue, name):
			return nil, nil, failf("error: unknown flag: %s\nSee 'kubectl --help' for usage.", name)
		case !hasValue:
			if i++; i >= len(args) {
				return nil, nil, failf("error: flag needs an argument: %s", name)
			}
			value = args[i]
		}
		flags[name] = append(flags[name], value)
	}
	return words, flags, nil
}

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// config is the part of a kubeconfig that chooses a cluster.
type config struct {
	CurrentContext string `yaml:"current-context"`
	Contexts       []struct {
		Name    string `yaml:"name"`
		Context struct {
			Cluster   string `yaml:"cluster"`
			Namespace string `yaml:"namespace"`
		} `yaml:"context"`
	} `yaml:"contexts"`
	Clusters []struct {
		Name    string `yaml:"name"`
		Cluster struct {
			Server string `yaml:"server"`
		} `yaml:"cluster"`
	} `yaml:"clusters"`
}

func readConfig(path string) (config, error) {
	var c config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, fmt.Errorf("cannot read the kubeconfig: %w", err)
	}
	if err := yaml.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("cannot parse the kubeconfig: %w", err)
	}
	return c, nil
}

// lookup is where a context goes: the server and the namespace.
func (c config) lookup(context string) (server, ns string, ok bool) {
	for _, x := range c.Contexts {
		if x.Name != context {
			continue
		}
		for _, cl := range c.Clusters {
			if cl.Name == x.Context.Cluster {
				server = cl.Cluster.Server
			}
		}
		return server, cmp.Or(x.Context.Namespace, "default"), true
	}
	return "", "", false
}

// configure is "kubectl config".
func (k *kubectl) configure() error {
	if len(k.words) == 0 {
		return errors.New("config needs current-context, get-contexts or use-context")
	}
	switch k.words[0] {
	case "current-context":
		k.printf("%s\n", k.config.CurrentContext)
		return nil
	case "get-contexts":
		rows := [][]string{{"CURRENT", "NAME", "CLUSTER", "NAMESPACE"}}
		for _, x := range k.config.Contexts {
			mark := ""
			if x.Name == k.config.CurrentContext {
				mark = "*"
			}
			rows = append(rows, []string{mark, x.Name, x.Context.Cluster, x.Context.Namespace})
		}
		k.table(rows)
		return nil
	case "use-context":
		return k.useContext()
	}
	return failf("error: the lab's cluster has no %q", "kubectl config "+k.words[0])
}

func (k *kubectl) useContext() error {
	if len(k.words) != 2 {
		return errors.New("name one context")
	}
	name := k.words[1]
	if _, _, ok := k.config.lookup(name); !ok {
		return failf("error: no context exists with the name: %q", name)
	}
	b, err := os.ReadFile(k.Kubeconfig)
	if err != nil {
		return fmt.Errorf("cannot read the kubeconfig: %w", err)
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "current-context:") {
			lines[i] = "current-context: " + name
		}
	}
	if err := os.WriteFile(k.Kubeconfig, []byte(strings.Join(lines, "\n")), 0o600); err != nil { //nolint:gosec // the kubeconfig is the one the caller named
		return fmt.Errorf("cannot write the kubeconfig: %w", err)
	}
	k.printf("Switched to context %q.\n", name)
	return nil
}
