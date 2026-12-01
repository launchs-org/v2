// Package service は、tunnel の中身(つなぐ権限の確認、数の制限、Pod への中継、記録)を行う。
package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"launchs/shared/apperror"
	"launchs/shared/model"
	"launchs/tunnel/src/authn"
	"launchs/tunnel/src/connector"
)

// DeployFinder は、持ち主の deploy を探すもの(実体は repository.DeployRepository)。
type DeployFinder interface {
	FindByID(requestContext context.Context, userID string, deployID string) (model.Deploy, error)
}

// SessionStore は、セッションの記録の保存先(実体は repository.TunnelSessionRepository)。
type SessionStore interface {
	Start(requestContext context.Context, session *model.TunnelSession) error
	Finish(requestContext context.Context, sessionID string, endedAt time.Time, bytesIn int64, bytesOut int64, reason string) error
}

// Options は、ForwardService の設定。
type Options struct {
	// MaxForward は、1 人のユーザーが、同時に持てる forward の数。
	MaxForward int

	// MaxDuration は、1 回の接続の最長の時間。
	MaxDuration time.Duration

	// DialTimeout は、Pod のポートにつなぐのを待つ時間。
	DialTimeout time.Duration

	// Instance は、この tunnel の名前(記録に残す)。
	Instance string

	// Now は、現在の時刻を返す関数(nil なら time.Now)。
	Now func() time.Time
}

// ForwardService は、forward(Pod のポートへの中継)を行う。
type ForwardService struct {
	deploys   DeployFinder
	sessions  SessionStore
	connector connector.Connector
	options   Options
	logger    *slog.Logger

	// mutex は、下の active を守る。
	mutex sync.Mutex

	// active は、ユーザーごとの、いま続いている forward の数。
	active map[string]int
}

// NewForwardService は、ForwardService を作る。
//
// 引数:
//   - deploys: 持ち主の deploy を探すもの。
//   - sessions: セッションの記録の保存先。
//   - podConnector: Pod を見つけて、つなぐもの。
//   - options: 設定。
//   - appLogger: ログの出力先。
//
// 戻り値:
//   - 作った ForwardService。
func NewForwardService(deploys DeployFinder, sessions SessionStore, podConnector connector.Connector, options Options, appLogger *slog.Logger) *ForwardService {
	// 省略された設定に、既定値を入れる。
	if options.Now == nil {
		options.Now = time.Now
	}
	return &ForwardService{deploys: deploys, sessions: sessions, connector: podConnector, options: options, logger: appLogger, active: map[string]int{}}
}

// ForwardRequest は、forward の要求。
type ForwardRequest struct {
	// Principal は、つなぐ人。
	Principal authn.Principal

	// DeployID は、つなぐ deploy の ID。
	DeployID string

	// Port は、Pod の中のポート番号。
	Port int

	// PodName は、指定された Pod の名前(空なら、自動で選ぶ)。
	PodName string

	// ClientIP は、接続元の IP アドレス(記録に残す)。
	ClientIP string
}

// Session は、確認が済んで、記録を始めた、1 回の接続。Run で中継し、Run を呼ばないときは、Abort で閉じる。
type Session struct {
	service   *ForwardService
	record    model.TunnelSession
	namespace string
	userID    string
	port      int
	finished  atomic.Bool
}

// ID は、セッションの ID を返す。
//
// 戻り値:
//   - セッションの ID。
func (session *Session) ID() string { return session.record.ID }

// PodName は、つなぐ Pod の名前を返す。
//
// 戻り値:
//   - Pod の名前。
func (session *Session) PodName() string { return session.record.PodName }

// Open は、forward を始められるかを確かめて、記録を始める(WebSocket にする前に呼ぶ)。
//
// 確かめること: ポートの範囲 → 持ち主の deploy(他人のものは not_found)→ API トークンの scope と対象(shell)
// → deploy が消える途中でないか → つなげる Pod があるか → 同時の数の上限。すべて通ったら、記録を始める。
// 戻り値の Session は、必ず、Run か Abort を呼ぶこと(数の枠と、記録を閉じるため)。
//
// 引数:
//   - requestContext: キャンセルや期限を伝える context。
//   - request: forward の要求。
//
// 戻り値:
//   - 始めたセッション。
//   - invalid_request(ポート)、forbidden(権限)、not_found(deploy、Pod)、conflict(起動していない)、too_many_requests(上限)、internal_error(記録の失敗)。
func (service *ForwardService) Open(requestContext context.Context, request ForwardRequest) (*Session, error) {
	// ポートの範囲を確かめる。
	if request.Port < 1 || request.Port > 65535 {
		return nil, apperror.New(apperror.KindInvalidRequest, "ポートは、1 から 65535 の番号を指定してください")
	}
	// 持ち主の deploy を探す(他人の deploy は、存在しないものとして扱う)。
	deploy, findError := service.deploys.FindByID(requestContext, request.Principal.UserID, request.DeployID)
	if findError != nil {
		return nil, findError
	}
	// API トークンなら、shell の scope と対象を確かめる。
	if request.Principal.APIToken != nil {
		if authorizeError := request.Principal.APIToken.AuthorizeShell(deploy.ID, deploy.ProjectID); authorizeError != nil {
			return nil, apperror.New(apperror.KindForbidden, "この API トークンでは、この deploy につなげません(shell の権限と、対象を確かめてください)")
		}
	}
	// 消える途中の deploy には、つなげない。
	if deploy.Status == model.DeployStatusDeleting || deploy.Status == model.DeployStatusDeleteFailed {
		return nil, apperror.New(apperror.KindConflict, "この deploy は、削除の途中です")
	}
	// つなげる Pod を決める(プロジェクトの namespace は、プロジェクトの ID と同じ)。
	podName, podError := service.connector.FindPod(requestContext, deploy.ProjectID, deploy.ID, request.PodName)
	if errors.Is(podError, connector.ErrPodNotFound) {
		return nil, apperror.New(apperror.KindNotFound, "指定された Pod は、この deploy にありません")
	}
	if errors.Is(podError, connector.ErrNoReadyPod) {
		return nil, apperror.New(apperror.KindConflict, "この deploy は、いま、起動しているアプリ(Pod)がありません。起動してから、もう一度つないでください")
	}
	if podError != nil {
		service.logger.Error("Pod を探せませんでした", "deployId", deploy.ID, "error", podError)
		return nil, apperror.New(apperror.KindInternal, "Pod を探せませんでした")
	}
	// 同時の数の上限を確かめて、枠を取る。
	if !service.acquire(request.Principal.UserID) {
		return nil, apperror.New(apperror.KindTooManyRequests, "同時につなげる数の上限に達しています。使っていない接続を閉じてください")
	}
	// 記録を始める(記録できないときは、つなぎ始めない。誰がつないだかを残せないため)。
	record := model.TunnelSession{
		ID: model.TunnelSessionIDPrefix + uuid.NewString(), UserID: request.Principal.UserID, ProjectID: deploy.ProjectID, DeployID: deploy.ID, PodName: podName,
		Kind: model.TunnelKindForward, Detail: strconv.Itoa(request.Port), TokenID: request.Principal.TokenID(), ClientIP: request.ClientIP, Instance: service.options.Instance, StartedAt: service.options.Now(),
	}
	if startError := service.sessions.Start(requestContext, &record); startError != nil {
		service.release(request.Principal.UserID)
		return nil, startError
	}
	return &Session{service: service, record: record, namespace: deploy.ProjectID, userID: request.Principal.UserID, port: request.Port}, nil
}

// Abort は、中継を始めずに、セッションを閉じる(WebSocket にできなかったときなど)。
//
// 引数:
//   - reason: 終わった理由(model.TunnelClose...)。
func (session *Session) Abort(reason string) {
	// 中継した量は 0 で、閉じる。
	session.finish(0, 0, reason)
}

// finish は、記録を閉じて、数の枠を返す。2 回目からは、何もしない。
//
// 引数:
//   - bytesIn: 手元から Pod へ流れた量。
//   - bytesOut: Pod から手元へ流れた量。
//   - reason: 終わった理由。
func (session *Session) finish(bytesIn int64, bytesOut int64, reason string) {
	// 1 回だけ行う。
	if !session.finished.CompareAndSwap(false, true) {
		return
	}
	// 数の枠を返す。
	session.service.release(session.userID)
	// 終わりを記録する(呼び出し元の context は、もう切れていることがあるので、別の context を使う)。
	recordContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if finishError := session.service.sessions.Finish(recordContext, session.record.ID, session.service.options.Now(), bytesIn, bytesOut, reason); finishError != nil {
		session.service.logger.Error("接続の終わりを記録できませんでした", "sessionId", session.record.ID, "error", finishError)
	}
}

// Run は、手元の接続(client)と、Pod のポートを、つないで、どちらかが閉じるまで、中継する。
//
// 処理の流れ: Pod のポートにつなぐ(失敗したら、理由を返す)→ 双方向に、バイト列を流す → どちらかが終わる、
// 最長の時間になる、context が終わる、のどれかで止める → 両方を閉じて、記録を閉じる。
//
// 引数:
//   - serveContext: 止める合図(サーバーの停止など)を伝える context。
//   - client: 手元からの接続(WebSocket を net.Conn にしたもの)。中継したあとは、この中で閉じる。Pod につなげなかったときは、閉じない(呼び出し側が、理由をつけて閉じる)。
//
// 戻り値:
//   - Pod につなげなかったときの、利用者に見せる理由。中継できたときは nil。
func (session *Session) Run(serveContext context.Context, client net.Conn) error {
	// 最長の時間を設ける。
	runContext, cancelRun := context.WithTimeout(serveContext, session.service.options.MaxDuration)
	defer cancelRun()
	// Pod のポートにつなぐ(待つ時間に上限を付ける)。
	dialContext, cancelDial := context.WithTimeout(runContext, session.service.options.DialTimeout)
	podConnection, dialError := session.service.connector.Dial(dialContext, session.namespace, session.record.PodName, session.port)
	cancelDial()
	if dialError != nil {
		session.service.logger.Warn("Pod のポートにつなげませんでした", "sessionId", session.record.ID, "error", dialError)
		session.finish(0, 0, model.TunnelClosePodUnreachable)
		return errors.New("Pod のポートにつなげませんでした。アプリが、そのポートで待ち受けているか、確かめてください")
	}
	defer func() { _ = podConnection.Close() }()
	// 双方向に流す。どちらかが終わったら、もう片方も止める。
	var bytesIn, bytesOut atomic.Int64
	var copying sync.WaitGroup
	finished := make(chan string, 2)
	copying.Add(2)
	go func() {
		defer copying.Done()
		copied, _ := io.Copy(podConnection, client)
		bytesIn.Store(copied)
		finished <- model.TunnelCloseClient
	}()
	go func() {
		defer copying.Done()
		copied, _ := io.Copy(client, podConnection)
		bytesOut.Store(copied)
		finished <- model.TunnelClosePodClosed
	}()
	// どちらかが終わるか、最長の時間になるか、止める合図が来るまで待つ。
	var closeReason string
	select {
	case closeReason = <-finished:
	case <-runContext.Done():
		closeReason = model.TunnelCloseMaxDuration
		if serveContext.Err() != nil {
			closeReason = model.TunnelCloseShutdown
		}
	}
	// 両方を閉じて、流している処理を止める(量を確定させるため、終わるのを、短い時間だけ待つ)。
	_ = podConnection.Close()
	_ = client.Close()
	copyDone := make(chan struct{})
	go func() { copying.Wait(); close(copyDone) }()
	select {
	case <-copyDone:
	case <-time.After(2 * time.Second):
	}
	session.finish(bytesIn.Load(), bytesOut.Load(), closeReason)
	return nil
}

// acquire は、ユーザーの forward の枠を 1 つ取る。
//
// 引数:
//   - userID: ユーザーの ID。
//
// 戻り値:
//   - 取れたら true。上限に達していたら false。
func (service *ForwardService) acquire(userID string) bool {
	// 排他して、数を数える。
	service.mutex.Lock()
	defer service.mutex.Unlock()
	if service.active[userID] >= service.options.MaxForward {
		return false
	}
	service.active[userID]++
	return true
}

// release は、ユーザーの forward の枠を 1 つ返す。
//
// 引数:
//   - userID: ユーザーの ID。
func (service *ForwardService) release(userID string) {
	// 排他して、数を減らす(0 になったら、項目を消す)。
	service.mutex.Lock()
	defer service.mutex.Unlock()
	service.active[userID]--
	if service.active[userID] <= 0 {
		delete(service.active, userID)
	}
}
