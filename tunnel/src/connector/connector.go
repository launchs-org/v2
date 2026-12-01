// Package connector は、deploy の Pod を見つけて、そのポートにつなぐ(k8s の port-forward)。
//
// tunnel の service からは、Connector のインターフェースだけを見る。試験では、偽物に替える。
package connector

import (
	"context"
	"errors"
	"net"
)

// ErrNoReadyPod は、つなげる(起動して、準備ができている)Pod が無いときのエラー。
var ErrNoReadyPod = errors.New("つなげる Pod がありません")

// ErrPodNotFound は、指定された Pod が、その deploy のものとして見つからないときのエラー。
var ErrPodNotFound = errors.New("指定された Pod が見つかりません")

// Connector は、deploy の Pod を見つけて、そのポートにつなぐもの。
type Connector interface {
	// FindPod は、deploy の Pod の名前を決める。
	//
	// 引数:
	//   - requestContext: キャンセルや期限を伝える context。
	//   - namespace: プロジェクトの namespace。
	//   - deployID: deploy の ID(Pod のラベルで探す)。
	//   - podName: 指定された Pod の名前。空なら、準備ができている Pod のうち 1 つを選ぶ。
	//
	// 戻り値:
	//   - Pod の名前。無ければ ErrNoReadyPod、指定された Pod が、その deploy の Pod でなければ ErrPodNotFound。
	FindPod(requestContext context.Context, namespace string, deployID string, podName string) (string, error)

	// Dial は、Pod の中の localhost:port に、つなぐ。閉じると、転送も終わる。
	//
	// 引数:
	//   - requestContext: キャンセルや期限を伝える context(つなぐのを待つ間だけ。つないだあとの接続の寿命は、返した接続を閉じるまで)。
	//   - namespace: プロジェクトの namespace。
	//   - podName: Pod の名前。
	//   - port: Pod の中のポート番号。
	//
	// 戻り値:
	//   - つながった接続。つなげなければ、理由つきのエラー。
	Dial(requestContext context.Context, namespace string, podName string, port int) (net.Conn, error)
}

// DisabledConnector は、k8s につながない(KUBERNETES_ACCESS=none。開発用)ときの Connector。どの Pod も、つなげるものが無い、と答える。
type DisabledConnector struct{}

// FindPod は、常に ErrNoReadyPod を返す。
func (DisabledConnector) FindPod(context.Context, string, string, string) (string, error) {
	// k8s につながっていないので、つなげる Pod は無い。
	return "", ErrNoReadyPod
}

// Dial は、常にエラーを返す。
func (DisabledConnector) Dial(context.Context, string, string, int) (net.Conn, error) {
	// k8s につながっていないので、つなげない。
	return nil, ErrNoReadyPod
}
