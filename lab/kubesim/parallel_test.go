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
	"fmt"
	"strings"
	"sync"
	"testing"
)

// Commands that run at the same time all find their way into the cluster.
func TestParallel(t *testing.T) {
	l := newLab(t)
	l.run(0, "apply -f web.yaml")
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() { l.run(0, fmt.Sprintf("label deployment web n%d=yes", i)) })
	}
	wg.Wait()
	labels := l.run(0, "get deployment web -o json")
	if got := strings.Count(labels, `": "yes"`); got != 20 {
		t.Errorf("%d of 20 labels are there:\n%s", got, labels)
	}
}
