/*
Copyright 2026 The Knative Authors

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

package eventshub

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"knative.dev/reconciler-test/pkg/environment"
)

func TestInstallFailureIsolation(t *testing.T) {
	const childEnv = "RECONCILER_TEST_EVENTSHUB_FAILURE_CHILD"
	if os.Getenv(childEnv) == "1" {
		t.Run("failed-install", func(t *testing.T) {
			t.Parallel()
			t.Cleanup(func() { t.Log("install cleanup completed") })
			ctx := environment.ContextWith(context.Background(), &environment.MagicEnvironment{})
			Install("hub", func(context.Context, map[string]string) error {
				return errors.New("injected eventshub option failure")
			})(ctx, t)
			t.Error("install continued after failure")
		})
		t.Run("unaffected", func(t *testing.T) { t.Parallel(); t.Log("unaffected test completed") })
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestInstallFailureIsolation$", "-test.v")
	cmd.Env = append(os.Environ(), childEnv+"=1")
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("expected ordinary test failure, got %v:\n%s", err, output)
	}
	for _, marker := range []string{"injected eventshub option failure", "install cleanup completed", "--- PASS: TestInstallFailureIsolation/unaffected"} {
		if !strings.Contains(string(output), marker) {
			t.Errorf("missing %q in output:\n%s", marker, output)
		}
	}
	if strings.Contains(string(output), "install continued after failure") {
		t.Fatalf("install continued:\n%s", output)
	}
}
