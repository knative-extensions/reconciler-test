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

package environment

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	kubeclient "knative.dev/pkg/client/injection/kube/client"
)

// Run real failing subtests in a subprocess: logger.Fatal would exit before
// the sibling test and cleanup markers, whereas testing.T.Fatal isolates them.
func TestEnvironmentInitializationFailureIsolation(t *testing.T) {
	const childEnv = "RECONCILER_TEST_INITIALIZATION_FAILURE_CHILD"
	if os.Getenv(childEnv) == "1" {
		for _, phase := range []string{"option", "namespace", "post-init"} {
			t.Run(phase, func(t *testing.T) {
				t.Parallel()
				t.Cleanup(func() {
					t.Log("cleanup completed: " + phase)
				})

				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					if phase == "namespace" {
						w.WriteHeader(http.StatusInternalServerError)
						json.NewEncoder(w).Encode(&metav1.Status{
							TypeMeta: metav1.TypeMeta{
								APIVersion: "v1",
								Kind:       "Status",
							},
							Status:  metav1.StatusFailure,
							Message: "injected namespace failure",
							Reason:  metav1.StatusReasonInternalError,
							Code:    http.StatusInternalServerError,
						})
						return
					}
					json.NewEncoder(w).Encode(&corev1.Namespace{
						TypeMeta: metav1.TypeMeta{
							APIVersion: "v1",
							Kind:       "Namespace",
						},
						ObjectMeta: metav1.ObjectMeta{Name: "existing"},
					})
				}))
				t.Cleanup(server.Close)
				client, err := kubernetes.NewForConfig(&rest.Config{Host: server.URL})
				require.NoError(t, err)

				ctx := context.WithValue(context.Background(), kubeclient.Key{}, client)
				global := &MagicGlobalEnvironment{
					c:            ctx,
					FeatureMatch: regexp.MustCompile(".*"),
				}
				failure := errors.New("injected " + phase + " failure")
				fail := func(context.Context, Environment) (context.Context, error) {
					return nil, failure
				}

				opts := []EnvOpts{Managed(t), WithNamespace("existing")}
				switch phase {
				case "option":
					opts = append(opts, fail)
				case "post-init":
					opts = append(opts, func(ctx context.Context, env Environment) (context.Context, error) {
						return WithPostInit(ctx, fail), nil
					})
				}

				global.Environment(opts...)
				t.Error("initialization continued after failure")
			})
		}
		t.Run("unaffected", func(t *testing.T) {
			t.Parallel()
			t.Log("unaffected test completed")
		})
		return
	}

	cmd := exec.Command(os.Args[0], "-test.run=^TestEnvironmentInitializationFailureIsolation$", "-test.v")
	cmd.Env = append(os.Environ(), childEnv+"=1")
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr, "%s", output)
	require.Equal(t, 1, exitErr.ExitCode(), "%s", output)

	for _, phase := range []string{"option", "namespace", "post-init"} {
		require.Contains(t, string(output), "injected "+phase+" failure")
		require.Contains(t, string(output), "cleanup completed: "+phase)
	}
	require.Contains(t, string(output), "--- PASS: TestEnvironmentInitializationFailureIsolation/unaffected")
	require.NotContains(t, string(output), "initialization continued after failure")
}
