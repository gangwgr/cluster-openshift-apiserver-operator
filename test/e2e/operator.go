package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	g "github.com/onsi/ginkgo/v2"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/util/retry"

	operatorv1client "github.com/openshift/client-go/operator/clientset/versioned/typed/operator/v1"
	"github.com/openshift/cluster-openshift-apiserver-operator/pkg/operator/operatorclient"
	test "github.com/openshift/cluster-openshift-apiserver-operator/test/library"
	libraryapi "github.com/openshift/library-go/test/library/apiserver"
	library "github.com/openshift/library-go/test/library/encryption"
	"github.com/stretchr/testify/require"
)

var _ = g.Describe("[sig-api-machinery] openshift-apiserver operator", func() {
	g.It("[Operator][Serial] TestOperatorNamespace", func(ctx context.Context) {
		testOperatorNamespace(ctx, g.GinkgoTB())
	})
	// Stabilize waits can take ~22m each (before + cleanup); keep headroom above that.
	g.It("[Operator][Serial][Timeout:60m] TestRedeployOnConfigChange", func(ctx context.Context) {
		testRedeployOnConfigChange(ctx, g.GinkgoTB())
	})
	g.It("[Operator][Serial][Timeout:40m] TestEncryptionTypeAESCBC", func(ctx context.Context) {
		testEncryptionTypeAESCBC(ctx, g.GinkgoTB())
	})
})

func testOperatorNamespace(ctx context.Context, t testing.TB) {
	kubeConfig, err := test.NewClientConfigForTest()
	require.NoError(t, err)
	kubeClient, err := kubernetes.NewForConfig(kubeConfig)
	require.NoError(t, err)
	_, err = kubeClient.CoreV1().Namespaces().Get(ctx, operatorclient.OperatorNamespace, metav1.GetOptions{})
	require.NoError(t, err)
}

func testRedeployOnConfigChange(ctx context.Context, t testing.TB) {
	kubeConfig, err := test.NewClientConfigForTest()
	require.NoError(t, err)
	kubeClient, err := kubernetes.NewForConfig(kubeConfig)
	require.NoError(t, err)
	operatorClient, err := operatorv1client.NewForConfig(kubeConfig)
	require.NoError(t, err)
	updateOperatorUnsupportedConfigFn := func(reqCtx context.Context, t testing.TB, raw []byte) {
		err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
			apiServerOperator, err := operatorClient.OpenShiftAPIServers().Get(reqCtx, "cluster", metav1.GetOptions{})
			if err != nil {
				return err
			}
			apiServerOperator.Spec.UnsupportedConfigOverrides.Raw = raw
			_, err = operatorClient.OpenShiftAPIServers().Update(reqCtx, apiServerOperator, metav1.UpdateOptions{})
			return err
		})
		require.NoError(t, err)
	}

	// make sure that deployment is not in progress before and after the test
	require.NoError(t, libraryapi.WaitForAPIServerToStabilizeOnTheSameRevision(t, kubeClient.CoreV1().Pods(operatorclient.TargetNamespace)))
	t.Cleanup(func() {
		// Spec ctx is canceled when the It returns; cleanups need their own context.
		require.NoError(t, libraryapi.WaitForAPIServerToStabilizeOnTheSameRevision(t, kubeClient.CoreV1().Pods(operatorclient.TargetNamespace)))
	})

	deployment, err := kubeClient.AppsV1().Deployments(operatorclient.TargetNamespace).Get(ctx, "apiserver", metav1.GetOptions{})
	require.NoError(t, err)
	prevGeneration := deployment.Generation

	unsupportedConfigContent := map[string]map[string][]string{
		"apiServerArguments": {
			"shutdown-delay-duration": []string{"17s"},
		},
	}
	rawUnsupportedConfigContent, err := json.Marshal(unsupportedConfigContent)
	require.NoError(t, err)

	updateOperatorUnsupportedConfigFn(ctx, t, rawUnsupportedConfigContent)
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		updateOperatorUnsupportedConfigFn(cleanupCtx, t, nil)
	})

	err = wait.PollUntilContextTimeout(ctx, 1*time.Second, 2*time.Minute, true, func(ctx context.Context) (done bool, err error) {
		deployment, err := kubeClient.AppsV1().Deployments(operatorclient.TargetNamespace).Get(ctx, "apiserver", metav1.GetOptions{})
		if err != nil {
			return false, err
		}

		if deployment.Generation == prevGeneration {
			return false, nil
		}

		return true, nil
	})
	require.NoError(t, err)
}

func testEncryptionTypeAESCBC(ctx context.Context, t testing.TB) {
	// make sure that deployment is not in progress before and after the test
	cs := library.GetClients(t)
	libraryapi.WaitForAPIServerToStabilizeOnTheSameRevision(t, cs.Kube.CoreV1().Pods(operatorclient.TargetNamespace))
	defer libraryapi.WaitForAPIServerToStabilizeOnTheSameRevision(t, cs.Kube.CoreV1().Pods(operatorclient.TargetNamespace))

	library.TestEncryptionTypeAESCBC(ctx, t, library.BasicScenario{
		Namespace:                       operatorclient.GlobalMachineSpecifiedConfigNamespace,
		LabelSelector:                   "encryption.apiserver.operator.openshift.io/component" + "=" + operatorclient.TargetNamespace,
		EncryptionConfigSecretName:      fmt.Sprintf("encryption-config-%s", operatorclient.TargetNamespace),
		EncryptionConfigSecretNamespace: operatorclient.GlobalMachineSpecifiedConfigNamespace,
		OperatorNamespace:               operatorclient.OperatorNamespace,
		TargetGRs:                       library.WellKnownOASTargetGRs,
		AssertFunc:                      library.AssertWellKnownRoutes,
	})
}
