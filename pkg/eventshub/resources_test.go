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
	"testing"

	"github.com/stretchr/testify/require"

	"knative.dev/reconciler-test/pkg/environment"
)

func TestInstallFailureIsolation(t *testing.T) {
	const childEnv = "RECONCILER_TEST_EVENTSHUB_FAILURE_CHILD"
	if os.Getenv(childEnv) == "1" {
		t.Run("failed-install", func(t *testing.T) {
			t.Parallel()
			t.Cleanup(func() {
				t.Log("install cleanup completed")
			})

			ctx := environment.ContextWith(context.Background(), &environment.MagicEnvironment{})
			Install("hub", func(context.Context, map[string]string) error {
				return errors.New("injected eventshub option failure")
			})(ctx, t)
			t.Error("install continued after failure")
		})
		t.Run("unaffected", func(t *testing.T) {
			t.Parallel()
			t.Log("unaffected test completed")
		})
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestInstallFailureIsolation$", "-test.v")
	cmd.Env = append(os.Environ(), childEnv+"=1")
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr, "%s", output)
	require.Equal(t, 1, exitErr.ExitCode(), "%s", output)

	require.Contains(t, string(output), "injected eventshub option failure")
	require.Contains(t, string(output), "install cleanup completed")
	require.Contains(t, string(output), "--- PASS: TestInstallFailureIsolation/unaffected")
	require.NotContains(t, string(output), "install continued after failure")
}
