package connector

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/portforward"
	"k8s.io/client-go/transport/spdy"

	"launchs/shared/k8s"
)

// KubeConnector は、本物の k8s につなぐ Connector。
type KubeConnector struct {
	// clientset は、Pod の一覧を取るための k8s のクライアント。
	clientset kubernetes.Interface

	// restConfig は、port-forward の接続(SPDY)に使う、k8s への接続の設定。
	restConfig *rest.Config
}

// NewKubeConnector は、KubeConnector を作る。
//
// 引数:
//   - clientset: k8s のクライアント。
//   - restConfig: k8s への接続の設定。
//
// 戻り値:
//   - 作った KubeConnector。
func NewKubeConnector(clientset kubernetes.Interface, restConfig *rest.Config) *KubeConnector {
	// 受け取ったものを保持する。
	return &KubeConnector{clientset: clientset, restConfig: restConfig}
}

// FindPod は、deploy の Pod の名前を決める(Connector の実装)。
//
// 処理の流れ: namespace の中で、deploy の ID のラベルがある Pod を一覧する → 終了の途中でなく、Ready なものに絞る
// → 名前を指定されていれば、その Pod(その deploy のものでなければ ErrPodNotFound)、無ければ、名前順の先頭。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - namespace: プロジェクトの namespace。
//   - deployID: deploy の ID。
//   - podName: 指定された Pod の名前(空なら、自動で選ぶ)。
//
// 戻り値:
//   - Pod の名前。
func (kubeConnector *KubeConnector) FindPod(requestContext context.Context, namespace string, deployID string, podName string) (string, error) {
	// deploy の ID のラベルで、Pod を一覧する(他の deploy の Pod には、つながせない)。
	podList, listError := kubeConnector.clientset.CoreV1().Pods(namespace).List(requestContext, metav1.ListOptions{LabelSelector: k8s.DeployIDLabel + "=" + deployID})
	if listError != nil {
		return "", fmt.Errorf("Pod の一覧を取得できませんでした: %w", listError)
	}
	// 名前が指定されていれば、その Pod が一覧にあることを確かめる。
	if podName != "" {
		for index := range podList.Items {
			pod := &podList.Items[index]
			if pod.Name == podName {
				if !isReady(pod) {
					return "", ErrNoReadyPod
				}
				return pod.Name, nil
			}
		}
		return "", ErrPodNotFound
	}
	// 準備ができている Pod の名前を集めて、並べる(毎回、同じものが選ばれるように)。
	var readyNames []string
	for index := range podList.Items {
		if isReady(&podList.Items[index]) {
			readyNames = append(readyNames, podList.Items[index].Name)
		}
	}
	if len(readyNames) == 0 {
		return "", ErrNoReadyPod
	}
	sort.Strings(readyNames)
	return readyNames[0], nil
}

// isReady は、Pod が、つなげる状態(終了の途中ではなく、Running で、Ready)かを返す。
//
// 引数:
//   - pod: 確かめる Pod。
//
// 戻り値:
//   - つなげるなら true。
func isReady(pod *corev1.Pod) bool {
	// 終了の途中の Pod は、つなげない。
	if pod.DeletionTimestamp != nil || pod.Status.Phase != corev1.PodRunning {
		return false
	}
	// Ready の条件が True かを確かめる。
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady {
			return condition.Status == corev1.ConditionTrue
		}
	}
	return false
}

// Dial は、Pod の localhost:port につなぐ(Connector の実装)。
//
// 処理の流れ: Pod の portforward のサブリソースに、SPDY で接続する → tunnel の中の 127.0.0.1 の空きポートで、転送を始める
// → 準備ができたら、そのポートにつなぐ。返した接続を閉じると、転送も止まる。
// 127.0.0.1 の待ち受けは、tunnel のコンテナの中だけで、外からは見えない。
//
// 引数:
//   - requestContext: つなぐのを待つ間の、キャンセルや期限。
//   - namespace: プロジェクトの namespace。
//   - podName: Pod の名前。
//   - port: Pod の中のポート番号。
//
// 戻り値:
//   - つながった接続。つなげなければ、エラー。
func (kubeConnector *KubeConnector) Dial(requestContext context.Context, namespace string, podName string, port int) (net.Conn, error) {
	// port-forward の接続先の URL と、SPDY の接続の部品を作る。
	request := kubeConnector.clientset.CoreV1().RESTClient().Post().Resource("pods").Namespace(namespace).Name(podName).SubResource("portforward")
	transport, upgrader, roundTripperError := spdy.RoundTripperFor(kubeConnector.restConfig)
	if roundTripperError != nil {
		return nil, fmt.Errorf("k8s への接続を用意できませんでした: %w", roundTripperError)
	}
	dialer := spdy.NewDialer(upgrader, &http.Client{Transport: transport}, http.MethodPost, request.URL())
	// 127.0.0.1 の空きポート(0)から、Pod のポートへ転送する。転送のエラーの文章は、あとで、理由として使う。
	stopChannel := make(chan struct{})
	readyChannel := make(chan struct{})
	errorOutput := &lockedBuffer{}
	forwarder, forwarderError := portforward.NewOnAddresses(dialer, []string{"127.0.0.1"}, []string{"0:" + strconv.Itoa(port)}, stopChannel, readyChannel, io.Discard, errorOutput)
	if forwarderError != nil {
		return nil, fmt.Errorf("転送を用意できませんでした: %w", forwarderError)
	}
	// 転送を、別のゴルーチンで始める(終わるまで戻らない)。
	forwardDone := make(chan error, 1)
	go func() { forwardDone <- forwarder.ForwardPorts() }()
	// 準備ができるか、失敗するか、待つのをやめるまで待つ。
	select {
	case <-readyChannel:
	case forwardError := <-forwardDone:
		return nil, fmt.Errorf("Pod につなげませんでした: %w", forwardError)
	case <-requestContext.Done():
		close(stopChannel)
		return nil, requestContext.Err()
	}
	// 転送の入口(127.0.0.1 の空きポート)を調べて、つなぐ。
	forwardedPorts, portsError := forwarder.GetPorts()
	if portsError != nil || len(forwardedPorts) == 0 {
		close(stopChannel)
		return nil, fmt.Errorf("転送のポートを取得できませんでした: %v", portsError)
	}
	connection, dialError := (&net.Dialer{}).DialContext(requestContext, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(int(forwardedPorts[0].Local))))
	if dialError != nil {
		close(stopChannel)
		return nil, fmt.Errorf("転送の入口につなげませんでした: %w", dialError)
	}
	return &forwardedConnection{Conn: connection, stopChannel: stopChannel, errorOutput: errorOutput}, nil
}

// forwardedConnection は、転送の入口につないだ接続。閉じると、転送(Pod への SPDY の接続)も止める。
type forwardedConnection struct {
	net.Conn

	// stopChannel は、閉じると、転送が止まるチャンネル。
	stopChannel chan struct{}

	// errorOutput は、転送が出したエラーの文章(Pod のポートにつなげなかった理由など)。
	errorOutput *lockedBuffer

	// closeOnce は、閉じる処理を、1 回だけにする。
	closeOnce sync.Once
}

// Close は、接続を閉じて、転送も止める。
//
// 戻り値:
//   - 接続を閉じたときのエラー。
func (connection *forwardedConnection) Close() error {
	// 転送を止めてから、接続を閉じる(2 回目からは、何もしない)。
	var closeError error
	connection.closeOnce.Do(func() {
		close(connection.stopChannel)
		closeError = connection.Conn.Close()
	})
	return closeError
}

// ForwardError は、転送が出したエラーの文章(あれば)を返す。Pod のポートが待ち受けていないときなどの理由に使う。
//
// 戻り値:
//   - エラーの文章。無ければ空。
func (connection *forwardedConnection) ForwardError() string {
	// 最後の行だけを、短くして返す。
	text := strings.TrimSpace(connection.errorOutput.String())
	if text == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	return lines[len(lines)-1]
}

// lockedBuffer は、複数のゴルーチンから書ける、文章をためる入れ物。
type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

// Write は、文章を足す(io.Writer の実装)。ためる量は、4 KiB までにする。
//
// 引数:
//   - data: 足す文章。
//
// 戻り値:
//   - 受け取った量と、エラー(常に nil)。
func (locked *lockedBuffer) Write(data []byte) (int, error) {
	// 排他して、上限までためる。
	locked.mutex.Lock()
	defer locked.mutex.Unlock()
	if locked.buffer.Len() < 4096 {
		locked.buffer.Write(data)
	}
	return len(data), nil
}

// String は、ためた文章を返す。
//
// 戻り値:
//   - ためた文章。
func (locked *lockedBuffer) String() string {
	// 排他して、読む。
	locked.mutex.Lock()
	defer locked.mutex.Unlock()
	return locked.buffer.String()
}
