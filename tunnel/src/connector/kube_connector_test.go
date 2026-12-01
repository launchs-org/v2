package connector

import (
	"context"
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"launchs/shared/k8s"
)

// newPod は、試験用の Pod を作る。
//
// 引数:
//   - name: Pod の名前。
//   - deployID: deploy の ID(ラベルに入れる。空ならラベルなし)。
//   - ready: Running で Ready にするか。
//   - terminating: 終了の途中にするか。
//
// 戻り値:
//   - 作った Pod。
func newPod(name string, deployID string, ready bool, terminating bool) *corev1.Pod {
	// ラベルと、状態を入れる。
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "project-1"}}
	if deployID != "" {
		pod.Labels = map[string]string{k8s.DeployIDLabel: deployID}
	}
	if ready {
		pod.Status = corev1.PodStatus{Phase: corev1.PodRunning, Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: corev1.ConditionTrue}}}
	} else {
		pod.Status = corev1.PodStatus{Phase: corev1.PodPending}
	}
	if terminating {
		now := metav1.NewTime(time.Now())
		pod.DeletionTimestamp = &now
	}
	return pod
}

// TestFindPod は、Pod の選び方(ラベル、Ready、終了の途中、指定、並び順)を確認する。
func TestFindPod(testingT *testing.T) {
	// いろいろな状態の Pod を入れた、偽のクラスタを作る。
	clientset := fake.NewSimpleClientset(
		newPod("web-b", "deploy-1", true, false),
		newPod("web-a", "deploy-1", true, false),
		newPod("web-pending", "deploy-1", false, false),
		newPod("web-old", "deploy-1", true, true),
		newPod("other", "deploy-2", true, false),
		newPod("unlabeled", "", true, false),
	)
	kubeConnector := NewKubeConnector(clientset, nil)
	ctx := context.Background()
	// 指定がなければ、Ready なものを名前順に並べた先頭。終了の途中、Pending、他の deploy は、選ばれない。
	if name, findError := kubeConnector.FindPod(ctx, "project-1", "deploy-1", ""); findError != nil || name != "web-a" {
		testingT.Fatalf("web-a が選ばれるはず: %q %v", name, findError)
	}
	// 指定すれば、その Pod。
	if name, findError := kubeConnector.FindPod(ctx, "project-1", "deploy-1", "web-b"); findError != nil || name != "web-b" {
		testingT.Fatalf("web-b が選ばれるはず: %q %v", name, findError)
	}
	// 他の deploy の Pod や、無い名前の指定は、ErrPodNotFound。
	for _, wrong := range []string{"other", "unlabeled", "nothing"} {
		if _, findError := kubeConnector.FindPod(ctx, "project-1", "deploy-1", wrong); !errors.Is(findError, ErrPodNotFound) {
			testingT.Errorf("%s は ErrPodNotFound のはず: %v", wrong, findError)
		}
	}
	// 指定した Pod が、まだ Ready でないときは、ErrNoReadyPod。
	for _, notReady := range []string{"web-pending", "web-old"} {
		if _, findError := kubeConnector.FindPod(ctx, "project-1", "deploy-1", notReady); !errors.Is(findError, ErrNoReadyPod) {
			testingT.Errorf("%s は ErrNoReadyPod のはず: %v", notReady, findError)
		}
	}
	// deploy に Pod が 1 つも無ければ、ErrNoReadyPod。
	if _, findError := kubeConnector.FindPod(ctx, "project-1", "deploy-none", ""); !errors.Is(findError, ErrNoReadyPod) {
		testingT.Fatalf("Pod が無ければ ErrNoReadyPod のはず: %v", findError)
	}
}

// TestDisabledConnector は、k8s につながないときの Connector が、つなげないと答えることを確認する。
func TestDisabledConnector(testingT *testing.T) {
	// どちらの操作も、エラーを返す。
	disabled := DisabledConnector{}
	if _, findError := disabled.FindPod(context.Background(), "ns", "deploy", ""); !errors.Is(findError, ErrNoReadyPod) {
		testingT.Fatalf("FindPod は ErrNoReadyPod のはず: %v", findError)
	}
	if _, dialError := disabled.Dial(context.Background(), "ns", "pod", 80); dialError == nil {
		testingT.Fatal("Dial は、エラーになるはず")
	}
}
