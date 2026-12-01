package config

import (
	"strings"
	"testing"
	"time"

	sharedconfig "launchs/shared/config"
)

// readerFor は、指定した環境変数だけを持つ EnvironmentReader を作る。
//
// 引数:
//   - values: 環境変数の名前と値。
//
// 戻り値:
//   - 作った EnvironmentReader。
func readerFor(values map[string]string) *sharedconfig.EnvironmentReader {
	// 名前から値を引く関数を渡して、作る。
	return sharedconfig.NewEnvironmentReader(func(name string) (string, bool) {
		value, exists := values[name]
		return value, exists
	})
}

// TestLoadTunnelConfigDefaults は、必須の値だけで、既定の値が入ることを確認する。
func TestLoadTunnelConfigDefaults(testingT *testing.T) {
	// 必須の 3 つだけを渡す。
	loaded, loadError := LoadTunnelConfig(readerFor(map[string]string{"DATABASE_URL": "postgres://x", "KUBERNETES_ACCESS": "none", "AUTH_JWKS_URL": "http://auth/jwks"}))
	if loadError != nil {
		testingT.Fatalf("読めるはず: %v", loadError)
	}
	// 既定の値を確かめる。
	if !loaded.Enabled || loaded.MaxForward != 20 || loaded.MaxDuration != 8*time.Hour || loaded.PingInterval != 25*time.Second || loaded.ListenAddress != ":8080" {
		testingT.Fatalf("既定の値が違う: %+v", loaded)
	}
}

// TestLoadTunnelConfigRejects は、不正な値を、まとめて報告することを確認する。
func TestLoadTunnelConfigRejects(testingT *testing.T) {
	// 不正な値を、いくつか渡す。
	_, loadError := LoadTunnelConfig(readerFor(map[string]string{
		"DATABASE_URL": "postgres://x", "KUBERNETES_ACCESS": "none", "AUTH_JWKS_URL": "http://auth/jwks",
		"TUNNEL_ENABLED": "yes", "TUNNEL_MAX_FORWARD": "0", "TUNNEL_PING_INTERVAL": "-1s",
	}))
	if loadError == nil {
		testingT.Fatal("不正な値は、エラーになるはず")
	}
	// 問題の名前が、全て含まれるはず。
	for _, name := range []string{"TUNNEL_ENABLED", "TUNNEL_MAX_FORWARD", "TUNNEL_PING_INTERVAL"} {
		if !strings.Contains(loadError.Error(), name) {
			testingT.Errorf("%s の問題が、報告に含まれるはず: %v", name, loadError)
		}
	}
}
