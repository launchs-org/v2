package cluster

import (
	"context"
	"fmt"
	"reflect"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"launchs/shared/k8s"
)

const (
	// isolationPolicyName は、プロジェクトの namespace に作る、隔離の NetworkPolicy の名前。
	isolationPolicyName = "launchs-isolation"

	// namespaceNameLabel は、k8s が全ての namespace に自動で付ける、namespace の名前のラベル。
	namespaceNameLabel = "kubernetes.io/metadata.name"

	// dnsNamespace と dnsPodLabelName、dnsPodLabelValue は、クラスターの DNS(CoreDNS)の Pod を選ぶための値。
	dnsNamespace     = "kube-system"
	dnsPodLabelName  = "k8s-app"
	dnsPodLabelValue = "kube-dns"
	dnsPortNumber    = 53

	// systemNamespace は、launchs 本体(backend、tunnel など)が動く namespace(deploy/namespace.yaml)。
	systemNamespace = "launchs"
	// systemPodLabelName は、本体の Pod の名前を表すラベル。
	systemPodLabelName = "app.kubernetes.io/name"
)

// systemIngressPodNames は、プロジェクトの Pod への入ってくる通信を許可する、本体の Pod の名前(ラベルの値)。
// backend(deploy の操作や確認)と tunnel(手元のツールの接続の中継)だけで、他の本体の Pod は許可しない。
var systemIngressPodNames = []string{"backend", "tunnel"}

// buildIsolationPolicy は、プロジェクトの namespace を、他から隔離する NetworkPolicy を組み立てる。
//
// namespace の中の全ての Pod に、次を適用する(Cilium は、ポリシーが選んだ Pod だけを隔離するので、これが無いと、
// 全ての通信が許可される)。
//   - 入ってくる通信: 同じ namespace の Pod から。ingressNamespace があれば、その namespace(Traefik など)からも。
//     namespace launchs の backend と tunnel の Pod からも(tunnel は、手元のツールの接続を中継する)
//   - 出ていく通信: 同じ namespace の Pod、クラスターの DNS(UDP と TCP の 53)、インターネット(内部のネットワークを除く)
//
// 他のプロジェクト、システムの Pod、ノードの IP への通信は、止まる。
//
// 引数:
//   - namespaceName: 隔離する namespace(プロジェクトの ID)。
//   - ingressNamespace: 外からの通信を中継する namespace(Traefik など)。空なら、許可しない。
//   - blockedNetworks: インターネットへの出口の許可から除く、内部のネットワーク(CIDR)。空なら、既定(k8s.DefaultBlockedNetworks)。
//
// 戻り値:
//   - 組み立てた NetworkPolicy。
func buildIsolationPolicy(namespaceName string, ingressNamespace string, blockedNetworks []string) *networkingv1.NetworkPolicy {
	// 除くネットワークが指定されていなければ、既定を使う(隔離が外れた状態にならないようにする)。
	if len(blockedNetworks) == 0 {
		blockedNetworks = k8s.DefaultBlockedNetworks()
	}
	// ----- 入ってくる通信: 同じ namespace(空の podSelector は、同じ namespace の全ての Pod) -----
	ingressPeers := []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}}
	// 外からの通信を中継する namespace があれば、そこからも許可する。
	if ingressNamespace != "" {
		ingressPeers = append(ingressPeers, networkingv1.NetworkPolicyPeer{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{namespaceNameLabel: ingressNamespace}},
		})
	}

	// launchs 本体の backend と tunnel(namespace launchs の、その名前の Pod)からも許可する。
	ingressPeers = append(ingressPeers, networkingv1.NetworkPolicyPeer{
		NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{namespaceNameLabel: systemNamespace}},
		PodSelector: &metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
			{Key: systemPodLabelName, Operator: metav1.LabelSelectorOpIn, Values: append([]string(nil), systemIngressPodNames...)},
		}},
	})

	// ----- 出ていく通信 -----
	udp, tcp := corev1.ProtocolUDP, corev1.ProtocolTCP
	dnsPort := intstr.FromInt32(dnsPortNumber)
	egressRules := []networkingv1.NetworkPolicyEgressRule{
		// 同じ namespace の Pod。
		{To: []networkingv1.NetworkPolicyPeer{{PodSelector: &metav1.LabelSelector{}}}},
		// クラスターの DNS(名前の解決に必要。UDP と TCP の両方)。
		{
			To: []networkingv1.NetworkPolicyPeer{{
				NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{namespaceNameLabel: dnsNamespace}},
				PodSelector:       &metav1.LabelSelector{MatchLabels: map[string]string{dnsPodLabelName: dnsPodLabelValue}},
			}},
			Ports: []networkingv1.NetworkPolicyPort{{Protocol: &udp, Port: &dnsPort}, {Protocol: &tcp, Port: &dnsPort}},
		},
		// インターネット(内部のネットワークを除く)。
		{To: []networkingv1.NetworkPolicyPeer{{IPBlock: &networkingv1.IPBlock{CIDR: "0.0.0.0/0", Except: append([]string(nil), blockedNetworks...)}}}},
	}

	// 全ての Pod に、入ってくる通信と出ていく通信の両方の規則を適用する。
	return &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: isolationPolicyName, Namespace: namespaceName, Labels: map[string]string{projectIDLabel: namespaceName}},
		Spec: networkingv1.NetworkPolicySpec{
			PodSelector: metav1.LabelSelector{},
			PolicyTypes: []networkingv1.PolicyType{networkingv1.PolicyTypeIngress, networkingv1.PolicyTypeEgress},
			Ingress:     []networkingv1.NetworkPolicyIngressRule{{From: ingressPeers}},
			Egress:      egressRules,
		},
	}
}

// ensureIsolationPolicy は、プロジェクトの namespace に、隔離の NetworkPolicy を作る。すでにあれば、内容を合わせる(冪等)。
//
// 設定(外からの通信を中継する namespace)を変えたあとや、手で書き換えられたあとも、次に呼ばれたときに、期待する内容に戻る。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - namespaceName: 隔離する namespace(プロジェクトの ID)。
//
// 戻り値:
//   - k8s への依頼に失敗したときのエラー。
func (operator *KubernetesDeploymentOperator) ensureIsolationPolicy(requestContext context.Context, namespaceName string) error {
	// 期待する内容を組み立てる。
	desiredPolicy := buildIsolationPolicy(namespaceName, operator.ingressNamespace, operator.blockedNetworks)
	policies := operator.clientset.NetworkingV1().NetworkPolicies(namespaceName)

	// まず作ってみる。
	_, createError := policies.Create(requestContext, desiredPolicy, metav1.CreateOptions{})
	if createError == nil {
		return nil
	}
	// すでにあるとき以外の失敗は、原因を包んで返す。
	if !apierrors.IsAlreadyExists(createError) {
		return fmt.Errorf("NetworkPolicy %s を作れませんでした: %w", isolationPolicyName, createError)
	}

	// すでにあるときは、内容が期待と同じなら何もせず、違えば(手で変えられた、設定が変わった)期待する内容に更新する。
	existingPolicy, getError := policies.Get(requestContext, isolationPolicyName, metav1.GetOptions{})
	if getError != nil {
		return fmt.Errorf("NetworkPolicy %s を取得できませんでした: %w", isolationPolicyName, getError)
	}
	if reflect.DeepEqual(existingPolicy.Spec, desiredPolicy.Spec) {
		return nil
	}
	desiredPolicy.ResourceVersion = existingPolicy.ResourceVersion
	if _, updateError := policies.Update(requestContext, desiredPolicy, metav1.UpdateOptions{}); updateError != nil {
		return fmt.Errorf("NetworkPolicy %s を更新できませんでした: %w", isolationPolicyName, updateError)
	}
	return nil
}
