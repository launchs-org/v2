// GitHub のコンテナのエントリポイント。
//
// GitHub の接続と、リポジトリから作るアプリの API(/api/v1/github)を持つ。ビルドを待って起動し、push のたびに反映する
// 見回りは、リーダーになった 1 つだけが動かす(PostgreSQL の advisory lock)。k8s にはつながない。
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"go.temporal.io/sdk/client"

	"launchs/backend/src/config"
	"launchs/backend/src/middlewares"
	backendservice "launchs/backend/src/service"
	"launchs/github/src/controller"
	"launchs/github/src/planner"
	"launchs/github/src/runner"
	"launchs/github/src/server"
	"launchs/github/src/service"
	sharedconfig "launchs/shared/config"
	"launchs/shared/credential"
	"launchs/shared/database"
	"launchs/shared/github"
	"launchs/shared/ingresshost"
	"launchs/shared/jwtverify"
	"launchs/shared/leader"
	"launchs/shared/logger"
	"launchs/shared/repository"
	"launchs/shared/template"
	"launchs/templates"
)

const (
	// leaderLockKey は、リーダー選出の advisory lock の鍵。watcher(7100001)から exporter(7100004)とは、別の値にする。
	leaderLockKey int64 = 7100005
	// leaderRetryInterval は、リーダーになれなかったときの、取り直しの間隔。
	leaderRetryInterval = 5 * time.Second
	// leaderHeartbeatInterval は、ロックの接続の生存を確かめる間隔。
	leaderHeartbeatInterval = 5 * time.Second
	// gracefulShutdownTimeout は、停止のときに、処理中のリクエストを待つ時間。
	gracefulShutdownTimeout = 10 * time.Second
)

// main は、run を呼んで、失敗したら、原因を表示して、異常終了する。
func main() {
	// 失敗は、標準エラー出力に書く。
	if runError := run(); runError != nil {
		fmt.Fprintln(os.Stderr, runError)
		os.Exit(1)
	}
}

// loadGitHubConfig は、環境変数から、GitHub の OAuth App の設定を読む。戻り先が無ければ、LAUNCHS_HOST から作る。
//
// 戻り値:
//   - 読んだ設定。
func loadGitHubConfig() github.Config {
	// 明示した戻り先を優先する。
	redirectURL := os.Getenv("GITHUB_OAUTH_REDIRECT_URL")
	if redirectURL == "" {
		if host := strings.TrimSpace(os.Getenv("LAUNCHS_HOST")); host != "" {
			redirectURL = "https://" + host + "/api/v1/github/callback"
		}
	}
	// インスタンスの ID(任意)。同じリポジトリを、複数の launchs が使うとき、workflow のファイル名を分ける。
	instanceID := strings.TrimSpace(os.Getenv("LAUNCHS_INSTANCE_ID"))
	if !github.ValidInstanceID(instanceID) {
		slog.Error("LAUNCHS_INSTANCE_ID は、小文字の英数字とハイフンの 31 文字までにしてください")
		os.Exit(1)
	}
	return github.Config{ClientID: os.Getenv("GITHUB_OAUTH_CLIENT_ID"), ClientSecret: os.Getenv("GITHUB_OAUTH_CLIENT_SECRET"), RedirectURL: redirectURL, InstanceID: instanceID}
}

// publicBaseURL は、この launchs の公開 URL を LAUNCHS_HOST から作る。
//
// 戻り値:
//   - 「https://ホスト」。指定が無ければ空。
func publicBaseURL() string {
	// workflow からの知らせは、インターネットから届くので https だけ。
	if host := strings.TrimSpace(os.Getenv("LAUNCHS_HOST")); host != "" {
		return "https://" + host
	}
	return ""
}

// newAuthentication は、認証のミドルウェアを決める(backend と同じ。ログインの access token だけを通す)。
//
// 引数:
//   - appLogger: ログの出力先。
//   - appConfig: 設定。
//
// 戻り値:
//   - ミドルウェア。
func newAuthentication(appLogger *slog.Logger, appConfig config.BackendConfig) echo.MiddlewareFunc {
	// JWKS が無いときは、開発用の仮の認証。
	if appConfig.AuthJWKSURL == "" {
		appLogger.Warn("開発用の仮の認証で動いている。本番では、AUTH_JWKS_URL を指定すること", "dev_user_id", appConfig.DevUserID)
		return middlewares.NewDevAuthenticationMiddleware(appConfig.DevUserID)
	}
	return middlewares.NewAccessTokenMiddleware(jwtverify.New(jwtverify.Options{URL: appConfig.AuthJWKSURL, Logger: appLogger}))
}

// run は、設定を読み、API と見回りを動かす。停止の合図(SIGINT、SIGTERM)で、安全に止まる。
//
// 戻り値:
//   - 起動できなかったときのエラー。
func run() error {
	// 設定の項目は、backend と同じ。
	appConfig, configError := config.LoadBackendConfig(sharedconfig.NewProcessEnvironmentReader())
	if configError != nil {
		return fmt.Errorf("設定を読み込めませんでした: %w", configError)
	}
	appLogger := logger.New(os.Stdout, "github", appConfig.LogLevel)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	appDatabase, databaseError := database.Open(appConfig.DatabaseURL)
	if databaseError != nil {
		return databaseError
	}
	defer func() { _ = database.Close(appDatabase) }()
	// 暗号化の鍵と OAuth App がそろわなければ、機能は無効(API は、無効と答える)。
	credentialKey := os.Getenv("EXPORT_CREDENTIAL_KEY")
	var cipher *credential.Cipher
	if credentialKey != "" {
		loaded, cipherError := credential.NewCipher(credentialKey)
		if cipherError != nil {
			return fmt.Errorf("EXPORT_CREDENTIAL_KEY が正しくありません: %w", cipherError)
		}
		cipher = loaded
	}
	githubConfig := loadGitHubConfig()
	stateKey := sha256.Sum256([]byte("launchs-github-oauth-state:" + credentialKey))
	projectRepository := repository.NewProjectRepository(appDatabase)
	appRepository := repository.NewGitHubAppRepository(appDatabase)
	connectionService := service.NewGitHubService(repository.NewGitHubRepository(appDatabase), cipher, githubConfig, stateKey[:])
	// データベースは、同梱のテンプレートから作る。
	templateRegistry, templateError := template.Load(templates.Files)
	if templateError != nil {
		return fmt.Errorf("テンプレートを読み込めませんでした: %w", templateError)
	}
	appPlanner := planner.New(templateRegistry)
	quotaRepository := repository.NewQuotaRepository(appDatabase)
	ingressDomainRepository := repository.NewIngressDomainRepository(appDatabase)
	appService := service.NewGitHubAppService(connectionService, appRepository, projectRepository, quotaRepository,
		service.Settings{Planner: appPlanner, Hostnames: ingressDomainRepository, BaseDomain: appConfig.IngressBaseDomain, MaxVolumeSizeMB: appConfig.VolumeMaxSizeMB, NotifyBaseURL: publicBaseURL()})
	cacheService := service.NewGitHubCacheService(connectionService, repository.NewGitHubCacheRepository(appDatabase))
	echoServer := server.New(appLogger, newAuthentication(appLogger, appConfig), controller.NewGitHubController(connectionService, cacheService, appConfig.IngressBaseDomain),
		controller.NewGitHubAppController(appService, repository.NewIngressRepository(appDatabase)),
		controller.NewGitHubHookController(github.NewActionsVerifier(publicBaseURL(), ""), appRepository, appLogger))
	// 見回りは、機能が有効なときだけ。
	workerDone := make(chan error, 1)
	if cipher == nil || !githubConfig.Enabled() {
		appLogger.Warn("GITHUB_OAUTH_CLIENT_ID / GITHUB_OAUTH_CLIENT_SECRET / 戻り先 / EXPORT_CREDENTIAL_KEY がそろっていないため、GitHub の機能は無効です")
		workerDone <- nil
	} else {
		temporalClient, temporalError := client.Dial(client.Options{HostPort: appConfig.TemporalAddress, Namespace: appConfig.TemporalNamespace})
		if temporalError != nil {
			return fmt.Errorf("Temporal に接続できませんでした: %w", temporalError)
		}
		defer temporalClient.Close()
		hostGenerator, hostError := ingresshost.NewGenerator(appConfig.IngressBaseDomain, appConfig.IngressReservedSubdomains)
		if hostError != nil {
			return fmt.Errorf("ホスト名の払い出しを準備できませんでした: %w", hostError)
		}
		deployRepository := repository.NewDeployRepository(appDatabase)
		ingressRepository := repository.NewIngressRepository(appDatabase)
		domainService := backendservice.NewIngressDomainService(ingressRepository, ingressDomainRepository, backendservice.NewTemporalIngressWorkflowStarter(temporalClient), hostGenerator)
		appRunner := runner.New(runner.Dependencies{
			Planner: appPlanner, Quotas: quotaRepository, Domains: domainService, Ingresses: ingressRepository,
			Apps: appRepository, Connections: connectionService, Builds: connectionService.Client(), Projects: projectRepository,
			Applies: repository.NewTemplateApplyRepository(appDatabase), Starter: backendservice.NewTemporalTemplateWorkflowStarter(temporalClient),
			Hosts: hostGenerator, Deploys: deployRepository,
			Updater: backendservice.NewDeployService(deployRepository, repository.NewDeployObservationRepository(appDatabase), backendservice.NewTemporalDeployWorkflowStarter(temporalClient)),
			Logger:  appLogger,
		})
		elector, electorError := leader.NewElector(appDatabase, leaderLockKey, leaderRetryInterval, leaderHeartbeatInterval, appLogger)
		if electorError != nil {
			return electorError
		}
		go func() {
			workerDone <- elector.Run(ctx, func(leaderContext context.Context) error {
				// 画面からの読み取りの依頼は、アプリの見回りと並べて処理する。
				var group sync.WaitGroup
				group.Go(func() { cacheService.Run(leaderContext, appLogger) })
				appRunner.Run(leaderContext)
				group.Wait()
				return nil
			})
		}()
	}
	// API を動かす。
	startConfig := echo.StartConfig{Address: fmt.Sprintf(":%d", appConfig.HTTPPort), HideBanner: true, HidePort: true, GracefulTimeout: gracefulShutdownTimeout}
	appLogger.Info("github を起動する", "port", appConfig.HTTPPort)
	serveError := startConfig.Start(ctx, echoServer)
	stop()
	workerError := <-workerDone
	if errors.Is(workerError, context.Canceled) {
		workerError = nil
	}
	return errors.Join(serveError, workerError)
}
