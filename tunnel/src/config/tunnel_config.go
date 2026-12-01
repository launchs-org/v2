// Package config は、tunnel の設定を、環境変数から読み込む。
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	sharedconfig "launchs/shared/config"
	"launchs/shared/k8s"
	"launchs/shared/logger"
)

const (
	// defaultListenAddress は、待ち受けるアドレスの既定。
	defaultListenAddress = ":8080"

	// defaultMaxForward は、1 人のユーザーが、同時に持てる forward の数の既定(この tunnel の 1 つあたり)。
	defaultMaxForward = 20

	// defaultMaxDuration は、1 回の接続の最長の時間の既定。
	defaultMaxDuration = 8 * time.Hour

	// defaultPingInterval は、Cloudflare などが無通信で切らないよう、WebSocket の ping を送る間隔の既定(Cloudflare は約 100 秒で切る)。
	defaultPingInterval = 25 * time.Second

	// defaultDialTimeout は、Pod のポートにつなぐのを待つ時間の既定。
	defaultDialTimeout = 15 * time.Second
)

// TunnelConfig は、tunnel の設定。
type TunnelConfig struct {
	// DatabaseURL は、app データベースの接続先(環境変数 DATABASE_URL)。パスワードを含むので、ログに出さない。
	DatabaseURL string

	// LogLevel は、出力するログの最低のレベル(環境変数 LOG_LEVEL)。
	LogLevel slog.Level

	// Kubernetes は、k8s への接続の設定(環境変数 KUBERNETES_ACCESS、KUBECONFIG)。
	Kubernetes k8s.Settings

	// ListenAddress は、待ち受けるアドレス(環境変数 TUNNEL_LISTEN_ADDRESS。既定 :8080)。
	ListenAddress string

	// Enabled は、機能を使うか(環境変数 TUNNEL_ENABLED。既定 true)。false なら、つなぐ要求は、全て 503 で断る。
	Enabled bool

	// AuthJWKSURL は、ログインの access token を検証する公開鍵(JWKS)の URL(環境変数 AUTH_JWKS_URL)。
	AuthJWKSURL string

	// APITokenSecret は、API トークンの署名の秘密(環境変数 API_TOKEN_SECRET。backend と同じ値)。空なら、API トークンは受け付けない。
	APITokenSecret string

	// MaxForward は、1 人のユーザーが、同時に持てる forward の数(環境変数 TUNNEL_MAX_FORWARD。既定 20)。
	MaxForward int

	// MaxDuration は、1 回の接続の最長の時間(環境変数 TUNNEL_MAX_DURATION。既定 8 時間)。
	MaxDuration time.Duration

	// PingInterval は、WebSocket の ping を送る間隔(環境変数 TUNNEL_PING_INTERVAL。既定 25 秒)。
	PingInterval time.Duration

	// DialTimeout は、Pod のポートにつなぐのを待つ時間(環境変数 TUNNEL_DIAL_TIMEOUT。既定 15 秒)。
	DialTimeout time.Duration

	// Instance は、この tunnel の名前(環境変数 HOSTNAME。Pod の名前。記録に残す)。
	Instance string
}

// LoadTunnelConfig は、環境変数から、tunnel の設定を読み込む。
//
// 設定に問題があっても止まらず、見つかった全ての問題をまとめて報告する。
//
// 引数:
//   - reader: 環境変数を読む EnvironmentReader。
//
// 戻り値:
//   - 読み込んだ設定。問題があったときは、ゼロ値。
//   - エラー。問題があったとき、全ての問題の説明を含む。
func LoadTunnelConfig(reader *sharedconfig.EnvironmentReader) (TunnelConfig, error) {
	// 環境変数を読む。
	databaseURL := reader.RequiredString("DATABASE_URL")
	logLevelText := reader.OptionalString("LOG_LEVEL", "info")
	kubernetesSettings := k8s.ReadSettings(reader)
	listenAddress := reader.OptionalString("TUNNEL_LISTEN_ADDRESS", defaultListenAddress)
	enabledText := reader.OptionalString("TUNNEL_ENABLED", "true")
	authJWKSURL := reader.RequiredString("AUTH_JWKS_URL")
	apiTokenSecret := reader.OptionalString("API_TOKEN_SECRET", "")
	maxForward := reader.OptionalInt("TUNNEL_MAX_FORWARD", defaultMaxForward)
	maxDuration := reader.OptionalDuration("TUNNEL_MAX_DURATION", defaultMaxDuration)
	pingInterval := reader.OptionalDuration("TUNNEL_PING_INTERVAL", defaultPingInterval)
	dialTimeout := reader.OptionalDuration("TUNNEL_DIAL_TIMEOUT", defaultDialTimeout)
	loadError := reader.Err()
	// ログレベルと k8s の設定を確かめる。
	logLevel, levelError := logger.ParseLevel(logLevelText)
	if levelError != nil {
		loadError = errors.Join(loadError, fmt.Errorf("環境変数 LOG_LEVEL: %w", levelError))
	}
	if validateError := kubernetesSettings.Validate(); validateError != nil {
		loadError = errors.Join(loadError, validateError)
	}
	// 真偽の値は、true か false だけ。
	if enabledText != "true" && enabledText != "false" {
		loadError = errors.Join(loadError, errors.New("環境変数 TUNNEL_ENABLED は、true か false にしてください"))
	}
	// 数と時間は、正の値でなければならない(0 以下は、制限が効かなくなる)。
	for name, valid := range map[string]bool{
		"TUNNEL_MAX_FORWARD": maxForward > 0, "TUNNEL_MAX_DURATION": maxDuration > 0, "TUNNEL_PING_INTERVAL": pingInterval > 0, "TUNNEL_DIAL_TIMEOUT": dialTimeout > 0,
	} {
		if !valid {
			loadError = errors.Join(loadError, fmt.Errorf("環境変数 %s は、正の値でなければなりません", name))
		}
	}
	if loadError != nil {
		return TunnelConfig{}, loadError
	}
	return TunnelConfig{
		DatabaseURL: databaseURL, LogLevel: logLevel, Kubernetes: kubernetesSettings, ListenAddress: listenAddress, Enabled: enabledText == "true",
		AuthJWKSURL: authJWKSURL, APITokenSecret: apiTokenSecret, MaxForward: maxForward, MaxDuration: maxDuration, PingInterval: pingInterval, DialTimeout: dialTimeout,
		Instance: os.Getenv("HOSTNAME"),
	}, nil
}
