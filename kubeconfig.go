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
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// What she reads of a kubeconfig: context names, the namespace and the
// cluster a context points at, and where that cluster is. The users section,
// where the credentials are, is not decoded.

type kubeconfig struct {
	CurrentContext string `yaml:"current-context"`
	Contexts       []struct {
		Name    string `yaml:"name"`
		Context struct {
			Cluster string `yaml:"cluster"`
		} `yaml:"context"`
	} `yaml:"contexts"`
	Clusters []struct {
		Name    string `yaml:"name"`
		Cluster struct {
			Server        string `yaml:"server"`
			TLSServerName string `yaml:"tls-server-name"`
			ProxyURL      string `yaml:"proxy-url"`
		} `yaml:"cluster"`
	} `yaml:"clusters"`
}

// endpoint is where a context's API server is. It is only ever dialled,
// never printed and never written down.
type endpoint struct {
	server, serverName, proxy string
}

// kubeconfigPaths are the kubeconfig files kubectl would read, in order.
func kubeconfigPaths(args []string) []string {
	if p := flagValue(args, "--kubeconfig"); p != "" {
		return []string{p}
	}
	var paths []string
	for _, p := range filepath.SplitList(os.Getenv("KUBECONFIG")) {
		if p != "" {
			paths = append(paths, p)
		}
	}
	if len(paths) > 0 {
		return paths
	}
	if home, err := os.UserHomeDir(); err == nil {
		return []string{filepath.Join(home, ".kube", "config")}
	}
	return nil
}

// loadKubeconfig merges the kubeconfig files the way kubectl does: the first
// file to name something wins. A file that is missing or broken is skipped.
func loadKubeconfig(args []string) kubeconfig {
	var merged kubeconfig
	for _, p := range kubeconfigPaths(args) {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var k kubeconfig
		if yaml.Unmarshal(b, &k) != nil {
			continue
		}
		if merged.CurrentContext == "" {
			merged.CurrentContext = k.CurrentContext
		}
		merged.Contexts = append(merged.Contexts, k.Contexts...)
		merged.Clusters = append(merged.Clusters, k.Clusters...)
	}
	return merged
}

// has reports a context the kubeconfig really has.
func (k kubeconfig) has(context string) bool {
	for _, c := range k.Contexts {
		if c.Name == context {
			return true
		}
	}
	return false
}

// endpoint finds the API server of a context.
func (k kubeconfig) endpoint(context string) (endpoint, bool) {
	for _, c := range k.Contexts {
		if c.Name != context {
			continue
		}
		for _, cl := range k.Clusters {
			if cl.Name == c.Context.Cluster {
				return endpoint{cl.Cluster.Server, cl.Cluster.TLSServerName, cl.Cluster.ProxyURL}, cl.Cluster.Server != ""
			}
		}
		break
	}
	return endpoint{}, false
}

// currentContext is the context a command is for: the one typed, or the
// kubeconfig's current one. It is read from the file; kubectl is not asked.
func currentContext(args []string) string {
	if c := flagValue(args, "--context"); c != "" {
		return c
	}
	return loadKubeconfig(args).CurrentContext
}
