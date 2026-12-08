package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"launchs/cli/src/cli"
)

// recorded は、偽のサーバーが受けた要求 1 件。
type recorded struct {
	Method string
	Path   string
	Query  string
	Body   string
	Auth   string
}

// fakeAPI は、試験用の、偽の launchs の API。受けた要求を記録し、パスごとに、決めた応答を返す。
type fakeAPI struct {
	server   *httptest.Server
	mutex    sync.Mutex
	requests []recorded

	// handlers は、「メソッド パス」ごとの応答を作る関数(1 回ごとに呼ばれる)。無ければ 404。
	handlers map[string]func(request recorded) (int, string)
}

// newFakeAPI は、偽の API を立てる。
//
// 引数:
//   - testingT: テスト。
//
// 戻り値:
//   - 偽の API。
func newFakeAPI(testingT *testing.T) *fakeAPI {
	// サーバーを立てて、全ての要求を、記録してから、handlers に渡す。
	fake := &fakeAPI{handlers: map[string]func(recorded) (int, string){}}
	fake.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		entry := recorded{Method: request.Method, Path: request.URL.Path, Query: request.URL.RawQuery, Body: string(body), Auth: request.Header.Get("Authorization")}
		fake.mutex.Lock()
		fake.requests = append(fake.requests, entry)
		handler := fake.handlers[request.Method+" "+request.URL.Path]
		fake.mutex.Unlock()
		writer.Header().Set("Content-Type", "application/json")
		if handler == nil {
			writer.WriteHeader(http.StatusNotFound)
			_, _ = writer.Write([]byte(`{"error":{"code":"not_found","message":"見つかりません"}}`))
			return
		}
		status, response := handler(entry)
		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(response))
	}))
	testingT.Cleanup(fake.server.Close)
	return fake
}

// on は、「メソッド パス」の応答を決める(いつも同じ応答)。
func (fake *fakeAPI) on(method string, path string, status int, response string) {
	// 固定の応答を返す関数を登録する。
	fake.handlers[method+" "+path] = func(recorded) (int, string) { return status, response }
}

// sequence は、呼ばれるたびに、順に、違う応答を返す(最後の応答は、繰り返す)。
func (fake *fakeAPI) sequence(method string, path string, responses ...string) {
	// 呼ばれた回数で、応答を選ぶ。
	count := 0
	fake.handlers[method+" "+path] = func(recorded) (int, string) {
		index := count
		if index >= len(responses) {
			index = len(responses) - 1
		}
		count++
		return http.StatusOK, responses[index]
	}
}

// find は、記録した要求のうち、メソッドとパスが合うものを返す。
func (fake *fakeAPI) find(method string, path string) []recorded {
	// 一致するものを集める。
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	var found []recorded
	for _, entry := range fake.requests {
		if entry.Method == method && entry.Path == path {
			found = append(found, entry)
		}
	}
	return found
}

// result は、CLI の実行結果。
type result struct {
	code   int
	stdout string
	stderr string
}

// run は、CLI を、偽の API に向けて実行する(接続先とトークンは、環境変数で渡す)。
//
// 引数:
//   - testingT: テスト。
//   - fake: 偽の API(nil なら、接続先を指定しない)。
//   - stdin: 標準入力の中身。
//   - extraEnv: 追加の環境変数。
//   - args: コマンドラインの引数。
//
// 戻り値:
//   - 実行結果。
func run(testingT *testing.T, fake *fakeAPI, stdin string, extraEnv map[string]string, args ...string) result {
	// 環境変数を作る(設定ファイルは、試験ごとの一時フォルダに)。
	environment := map[string]string{"LAUNCHS_CONFIG": filepath.Join(testingT.TempDir(), "config.json")}
	if fake != nil {
		environment["LAUNCHS_URL"] = fake.server.URL
		environment["LAUNCHS_TOKEN"] = "lkt_test-token"
	}
	for key, value := range extraEnv {
		environment[key] = value
	}
	var stdout, stderr bytes.Buffer
	env := cli.Env{
		Stdin: strings.NewReader(stdin), Stdout: &stdout, Stderr: &stderr, Getenv: func(name string) string { return environment[name] },
		Sleep: func(time.Duration) {}, Version: "test",
	}
	code := RunContext(context.Background(), args, env)
	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// errorKind は、標準エラーの JSON から、kind を取り出す。
func errorKind(testingT *testing.T, text string) string {
	// {"error":{"kind":…}} を読む。
	var parsed struct {
		Error struct {
			Kind     string `json:"kind"`
			ExitCode int    `json:"exitCode"`
		} `json:"error"`
	}
	if decodeError := json.Unmarshal([]byte(strings.TrimSpace(text)), &parsed); decodeError != nil {
		testingT.Fatalf("標準エラーは JSON のはず: %q (%v)", text, decodeError)
	}
	return parsed.Error.Kind
}

// TestHelpAndUnknownCommand は、help が成功し、知らないコマンドが使い方の間違い(2)になることを確認する。
func TestHelpAndUnknownCommand(testingT *testing.T) {
	// 引数なしと help は、成功で、コマンドの一覧が出る。
	for _, args := range [][]string{{}, {"help"}, {"--help"}, {"deploys", "--help"}, {"deploys"}, {"help", "deploys", "env", "set"}} {
		outcome := run(testingT, nil, "", nil, args...)
		if outcome.code != 0 || !strings.Contains(outcome.stdout, "launchs") {
			testingT.Errorf("%v: 成功して、help が出るはず: code=%d out=%q", args, outcome.code, outcome.stdout)
		}
	}
	// 知らないコマンドは、2。
	outcome := run(testingT, nil, "", nil, "--json", "nope")
	if outcome.code != cli.ExitUsage || errorKind(testingT, outcome.stderr) != "usage" {
		testingT.Fatalf("使い方の間違いのはず: %d %q", outcome.code, outcome.stderr)
	}
	// 版。
	if outcome := run(testingT, nil, "", nil, "--version"); outcome.code != 0 || strings.TrimSpace(outcome.stdout) != "test" {
		testingT.Fatalf("版が出るはず: %q", outcome.stdout)
	}
}

// TestCatalog は、commands --json が、機械が読める形で、全てのコマンドと、破壊的な印を返すことを確認する。
func TestCatalog(testingT *testing.T) {
	// 一覧を JSON として読む。
	outcome := run(testingT, nil, "", nil, "commands", "--json")
	var catalog struct {
		Commands []struct {
			Name        string `json:"name"`
			Destructive bool   `json:"destructive"`
			Mutates     bool   `json:"mutates"`
		} `json:"commands"`
		ExitCodes map[string]int `json:"exitCodes"`
	}
	if outcome.code != 0 || json.Unmarshal([]byte(outcome.stdout), &catalog) != nil {
		testingT.Fatalf("JSON が出るはず: %d %q", outcome.code, outcome.stdout)
	}
	// 破壊的なコマンドに、印が付いている。読み取りのコマンドには、付いていない。
	destructive := map[string]bool{}
	names := map[string]bool{}
	for _, command := range catalog.Commands {
		names[command.Name] = true
		if command.Destructive {
			destructive[command.Name] = true
		}
	}
	for _, name := range []string{"projects rm", "deploys rm", "volumes rm", "ingresses rm", "services rm"} {
		if !destructive[name] {
			testingT.Errorf("%s は、destructive のはず", name)
		}
	}
	for _, name := range []string{"deploys ls", "deploys get", "deploys env set", "publish", "forward", "guide", "api", "login"} {
		if !names[name] {
			testingT.Errorf("%s が、一覧にあるはず", name)
		}
		if destructive[name] {
			testingT.Errorf("%s は、destructive でないはず", name)
		}
	}
	if catalog.ExitCodes["conflict"] != cli.ExitConflict || catalog.ExitCodes["wait_failed"] != cli.ExitWaitFailed {
		testingT.Errorf("終了コードの一覧が違う: %v", catalog.ExitCodes)
	}
}

// TestNotLoggedIn は、接続先もトークンも無いと、認証のエラー(3)になり、何も送らないことを確認する。
func TestNotLoggedIn(testingT *testing.T) {
	// 設定なしで、API を呼ぶコマンドを実行する。
	outcome := run(testingT, nil, "", nil, "--json", "projects", "ls")
	if outcome.code != cli.ExitAuth || errorKind(testingT, outcome.stderr) != "not_logged_in" {
		testingT.Fatalf("認証のエラーのはず: %d %q", outcome.code, outcome.stderr)
	}
}

// TestProjectsListPaginates は、一覧が全ページを集めて、JSON の配列で出ることと、人向けの表が出ることを確認する。
func TestProjectsListPaginates(testingT *testing.T) {
	// 2 ページに分かれた一覧を返す。
	fake := newFakeAPI(testingT)
	fake.handlers["GET /api/v1/projects"] = func(request recorded) (int, string) {
		if strings.Contains(request.Query, "cursor=next") {
			return 200, `{"projects":[{"projectId":"project-2","name":"two","status":"active"}],"nextCursor":null}`
		}
		return 200, `{"projects":[{"projectId":"project-1","name":"one","status":"active"}],"nextCursor":"next"}`
	}
	outcome := run(testingT, fake, "", nil, "projects", "ls", "--json")
	var items []map[string]any
	if outcome.code != 0 || json.Unmarshal([]byte(outcome.stdout), &items) != nil || len(items) != 2 || items[1]["name"] != "two" {
		testingT.Fatalf("2 件の配列のはず: %d %q", outcome.code, outcome.stdout)
	}
	// トークンが、Bearer で送られている。
	if requests := fake.find("GET", "/api/v1/projects"); requests[0].Auth != "Bearer lkt_test-token" {
		testingT.Fatalf("Bearer のトークンが送られるはず: %q", requests[0].Auth)
	}
	// 人向けは、表。
	table := run(testingT, fake, "", nil, "projects", "ls")
	if table.code != 0 || !strings.Contains(table.stdout, "project-1") || !strings.Contains(table.stdout, "名前") {
		testingT.Fatalf("表が出るはず: %q", table.stdout)
	}
}

// TestProjectNameResolvedAndDeploysList は、プロジェクトの名前が ID に解決され、その配下の deploy が一覧できることを確認する。
func TestProjectNameResolvedAndDeploysList(testingT *testing.T) {
	// プロジェクトの一覧と、deploy の一覧を用意する。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/projects", 200, `{"projects":[{"projectId":"project-aaa","name":"my-app","status":"active"}],"nextCursor":null}`)
	fake.on("GET", "/api/v1/projects/project-aaa/deploys", 200, `{"deploys":[{"deployId":"deploy-1","status":"active","spec":"small","replicas":1,"imageRef":"nginx:1"}],"nextCursor":null}`)
	// 名前で指定する。環境変数でも、同じ。
	for _, outcome := range []result{
		run(testingT, fake, "", nil, "deploys", "ls", "--project", "my-app", "--json"),
		run(testingT, fake, "", map[string]string{"LAUNCHS_PROJECT": "my-app"}, "deploys", "ls", "--json"),
	} {
		if outcome.code != 0 || !strings.Contains(outcome.stdout, "deploy-1") {
			testingT.Fatalf("deploy が出るはず: %d %q %q", outcome.code, outcome.stdout, outcome.stderr)
		}
	}
	// 無い名前は、対象が無い(4)。プロジェクトの指定が無いときは、使い方の間違い(2)。
	if outcome := run(testingT, fake, "", nil, "deploys", "ls", "--project", "nothing", "--json"); outcome.code != cli.ExitNotFound {
		testingT.Fatalf("4 のはず: %d", outcome.code)
	}
	if outcome := run(testingT, fake, "", nil, "deploys", "ls", "--json"); outcome.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", outcome.code)
	}
}

// TestErrorMapping は、サーバーのエラーが、終了コードと kind に変わることを確認する。
func TestErrorMapping(testingT *testing.T) {
	// ステータスごとの応答を用意する。
	fake := newFakeAPI(testingT)
	for status, code := range map[int]string{400: "invalid_request", 401: "unauthorized", 403: "forbidden", 404: "not_found", 409: "conflict", 503: "service_unavailable", 500: "internal_error"} {
		fake.on("GET", "/api/v1/deploy/d"+http.StatusText(status), status, `{"error":{"code":"`+code+`","message":"メッセージ"}}`)
	}
	cases := map[int]int{400: cli.ExitInvalid, 401: cli.ExitAuth, 403: cli.ExitAuth, 404: cli.ExitNotFound, 409: cli.ExitConflict, 503: cli.ExitUnavailable, 500: cli.ExitFailure}
	for status, wantCode := range cases {
		outcome := run(testingT, fake, "", nil, "--json", "deploys", "get", "d"+http.StatusText(status))
		if outcome.code != wantCode {
			testingT.Errorf("HTTP %d: 終了コードは %d のはず: %d", status, wantCode, outcome.code)
		}
	}
	// サーバーに届かないときは、6。
	unreachable := run(testingT, nil, "", map[string]string{"LAUNCHS_URL": "http://127.0.0.1:1", "LAUNCHS_TOKEN": "lkt_x"}, "--json", "projects", "ls")
	if unreachable.code != cli.ExitUnavailable || errorKind(testingT, unreachable.stderr) != "network" {
		testingT.Fatalf("つながらないときは 6 のはず: %d %q", unreachable.code, unreachable.stderr)
	}
}

// TestEnvSetMergesAndApplies は、環境変数の設定が、いまの値に混ざり、--apply で反映されることを確認する。
func TestEnvSetMergesAndApplies(testingT *testing.T) {
	// 反映待ちが無い deploy。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/deploy/deploy-1", 200, `{"deployId":"deploy-1","status":"active","config":{"env":{"A":"1","KEEP":"x"},"pending_env":null,"command":"run","pending_command":null,"args":["--v"],"pending_args":null}}`)
	fake.on("PUT", "/api/v1/deploy/deploy-1/config", 200, `{}`)
	fake.on("POST", "/api/v1/deploy/deploy-1/config/apply", 200, `{}`)
	// KEY=VALUE と .env ファイルから、足す(--apply なし)。
	envFile := filepath.Join(testingT.TempDir(), ".env")
	if writeError := os.WriteFile(envFile, []byte("# x\nFROM_FILE=\"a b\"\nA=overridden\n"), 0o600); writeError != nil {
		testingT.Fatal(writeError)
	}
	outcome := run(testingT, fake, "", nil, "deploys", "env", "set", "deploy-1", "B=2", "--file", envFile, "--json")
	if outcome.code != 0 {
		testingT.Fatalf("成功のはず: %d %q", outcome.code, outcome.stderr)
	}
	put := fake.find("PUT", "/api/v1/deploy/deploy-1/config")
	if len(put) != 1 || len(fake.find("POST", "/api/v1/deploy/deploy-1/config/apply")) != 0 {
		testingT.Fatalf("保存だけのはず: PUT=%d", len(put))
	}
	var saved struct {
		Env     map[string]string `json:"env"`
		Command string            `json:"command"`
		Args    []string          `json:"args"`
	}
	if json.Unmarshal([]byte(put[0].Body), &saved) != nil || saved.Env["KEEP"] != "x" || saved.Env["B"] != "2" || saved.Env["FROM_FILE"] != "a b" || saved.Env["A"] != "overridden" || saved.Command != "run" || len(saved.Args) != 1 {
		testingT.Fatalf("混ぜた結果が違う(コマンドと引数は、元のまま): %s", put[0].Body)
	}
	// --apply を付けると、続けて反映される。
	if outcome := run(testingT, fake, "", nil, "deploys", "env", "set", "deploy-1", "C=3", "--apply", "--json"); outcome.code != 0 || len(fake.find("POST", "/api/v1/deploy/deploy-1/config/apply")) != 1 {
		testingT.Fatalf("反映されるはず: %d %q", outcome.code, outcome.stderr)
	}
	// 形の違う指定は、使い方の間違い。何も送らない。
	before := len(fake.find("PUT", "/api/v1/deploy/deploy-1/config"))
	if outcome := run(testingT, fake, "", nil, "deploys", "env", "set", "deploy-1", "BAD", "--json"); outcome.code != cli.ExitUsage || len(fake.find("PUT", "/api/v1/deploy/deploy-1/config")) != before {
		testingT.Fatalf("使い方の間違いのはず: %d", outcome.code)
	}
}

// TestEnvSetUsesPendingAndUnset は、反映待ちがあるときは、それを元にすることと、unset を確認する。
func TestEnvSetUsesPendingAndUnset(testingT *testing.T) {
	// 反映待ちのある deploy(環境変数が違う)。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/deploy/deploy-1", 200, `{"status":"active","config":{"env":{"OLD":"1"},"pending_env":{"OLD":"1","PENDING":"p"},"command":null,"pending_command":null,"args":null,"pending_args":null}}`)
	fake.on("PUT", "/api/v1/deploy/deploy-1/config", 200, `{}`)
	if outcome := run(testingT, fake, "", nil, "deploys", "env", "unset", "deploy-1", "OLD", "--json"); outcome.code != 0 {
		testingT.Fatalf("成功のはず: %d %q", outcome.code, outcome.stderr)
	}
	put := fake.find("PUT", "/api/v1/deploy/deploy-1/config")
	var saved struct {
		Env map[string]string `json:"env"`
	}
	if json.Unmarshal([]byte(put[0].Body), &saved) != nil || len(saved.Env) != 1 || saved.Env["PENDING"] != "p" {
		testingT.Fatalf("反映待ちを元に、OLD だけ消えるはず: %s", put[0].Body)
	}
	// 無いキーの unset は、対象が無い(4)。
	if outcome := run(testingT, fake, "", nil, "deploys", "env", "unset", "deploy-1", "NOPE", "--json"); outcome.code != cli.ExitNotFound {
		testingT.Fatalf("4 のはず: %d", outcome.code)
	}
}

// TestDestructiveNeedsYes は、元に戻せない操作が、--yes なしでは、何も送らずに断られることを確認する。
func TestDestructiveNeedsYes(testingT *testing.T) {
	// 削除の API を用意する。
	fake := newFakeAPI(testingT)
	fake.on("DELETE", "/api/v1/deploy/deploy-1", 200, `{}`)
	fake.on("DELETE", "/api/v1/projects/project-1/volumes/volume-1", 200, `{}`)
	fake.on("DELETE", "/api/v1/projects/project-1", 200, `{}`)
	for _, args := range [][]string{{"deploys", "rm", "deploy-1"}, {"volumes", "rm", "volume-1", "--project", "project-1"}, {"projects", "rm", "project-1"}} {
		outcome := run(testingT, fake, "", nil, append(args, "--json")...)
		if outcome.code != cli.ExitUsage || errorKind(testingT, outcome.stderr) != "confirmation_required" || !strings.Contains(outcome.stderr, "--yes") {
			testingT.Errorf("%v: --yes を求めて、2 で終わるはず: %d %q", args, outcome.code, outcome.stderr)
		}
	}
	if len(fake.find("DELETE", "/api/v1/deploy/deploy-1"))+len(fake.find("DELETE", "/api/v1/projects/project-1")) != 0 {
		testingT.Fatal("確認なしでは、何も送らないはず")
	}
	// --yes があれば、削除する。
	if outcome := run(testingT, fake, "", nil, "deploys", "rm", "deploy-1", "--yes", "--json"); outcome.code != 0 || len(fake.find("DELETE", "/api/v1/deploy/deploy-1")) != 1 {
		testingT.Fatalf("削除されるはず: %d %q", outcome.code, outcome.stderr)
	}
}

// TestScaleWait は、--wait が、反映の終わりまで待つこと、失敗と時間切れが 7 になることを確認する。
func TestScaleWait(testingT *testing.T) {
	// applying → active と進む deploy。
	fake := newFakeAPI(testingT)
	fake.on("POST", "/api/v1/deploy/deploy-1/scale", 200, `{}`)
	fake.sequence("GET", "/api/v1/deploy/deploy-1", `{"deployId":"deploy-1","status":"applying"}`, `{"deployId":"deploy-1","status":"applying"}`, `{"deployId":"deploy-1","status":"active"}`)
	outcome := run(testingT, fake, "", nil, "deploys", "scale", "deploy-1", "2", "--wait", "--json")
	if outcome.code != 0 || !strings.Contains(outcome.stdout, `"active"`) || len(fake.find("GET", "/api/v1/deploy/deploy-1")) != 3 {
		testingT.Fatalf("active まで待つはず: %d %q %q", outcome.code, outcome.stdout, outcome.stderr)
	}
	if body := fake.find("POST", "/api/v1/deploy/deploy-1/scale")[0].Body; !strings.Contains(body, `"replicas":2`) {
		testingT.Fatalf("台数が送られるはず: %s", body)
	}
	// failed は 7。
	failing := newFakeAPI(testingT)
	failing.on("POST", "/api/v1/deploy/deploy-1/scale", 200, `{}`)
	failing.sequence("GET", "/api/v1/deploy/deploy-1", `{"status":"applying"}`, `{"status":"failed"}`)
	if outcome := run(testingT, failing, "", nil, "deploys", "scale", "deploy-1", "1", "--wait", "--json"); outcome.code != cli.ExitWaitFailed || errorKind(testingT, outcome.stderr) != "wait_failed" {
		testingT.Fatalf("7 のはず: %d %q", outcome.code, outcome.stderr)
	}
	// 時間切れも 7(待つ時間を、極端に短くする)。
	stuck := newFakeAPI(testingT)
	stuck.on("POST", "/api/v1/deploy/deploy-1/scale", 200, `{}`)
	stuck.on("GET", "/api/v1/deploy/deploy-1", 200, `{"status":"applying"}`)
	if outcome := run(testingT, stuck, "", nil, "deploys", "scale", "deploy-1", "1", "--wait", "--wait-timeout", "1ns", "--json"); outcome.code != cli.ExitWaitFailed || errorKind(testingT, outcome.stderr) != "wait_timeout" {
		testingT.Fatalf("時間切れは 7 のはず: %d %q", outcome.code, outcome.stderr)
	}
	// 台数が整数でないときは、使い方の間違い。
	if outcome := run(testingT, fake, "", nil, "deploys", "scale", "deploy-1", "many", "--json"); outcome.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", outcome.code)
	}
}

// TestImageUpdate は、イメージの更新が、--wait で反映を含むことと、変更なしでは待たないことを確認する。
func TestImageUpdate(testingT *testing.T) {
	// 変更ありの応答と、deploy の状態。
	fake := newFakeAPI(testingT)
	fake.on("PUT", "/api/v1/deploy/deploy-1/image", 200, `{"changed":true,"applied":true}`)
	fake.on("GET", "/api/v1/deploy/deploy-1", 200, `{"status":"active"}`)
	if outcome := run(testingT, fake, "", nil, "deploys", "image", "deploy-1", "app:v2", "--wait", "--json"); outcome.code != 0 {
		testingT.Fatalf("成功のはず: %d %q", outcome.code, outcome.stderr)
	}
	if body := fake.find("PUT", "/api/v1/deploy/deploy-1/image")[0].Body; !strings.Contains(body, `"apply":true`) || !strings.Contains(body, "app:v2") {
		testingT.Fatalf("--wait は apply を含むはず: %s", body)
	}
	// 変更なしなら、deploy を取りに行かない。
	same := newFakeAPI(testingT)
	same.on("PUT", "/api/v1/deploy/deploy-1/image", 200, `{"changed":false,"applied":false}`)
	if outcome := run(testingT, same, "", nil, "deploys", "image", "deploy-1", "app:v2", "--wait", "--json"); outcome.code != 0 || len(same.find("GET", "/api/v1/deploy/deploy-1")) != 0 {
		testingT.Fatalf("変更なしは、待たないはず: %d", outcome.code)
	}
}

// TestPublish は、publish が、Service、Ingress、ルール、反映の順に行い、URL を返すことを確認する。
func TestPublish(testingT *testing.T) {
	// Service が無い deploy を、公開する。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/projects", 200, `{"projects":[{"projectId":"project-p","name":"app","status":"active"}],"nextCursor":null}`)
	serviceCalls := 0
	fake.handlers["GET /api/v1/deploy/deploy-1/service"] = func(recorded) (int, string) {
		serviceCalls++
		if serviceCalls == 1 {
			return 404, `{"error":{"code":"not_found","message":"Service がありません"}}`
		}
		return 200, `{"serviceId":"service-1","status":"active","ports":[{"name":"http","port":8080,"protocol":"tcp"}]}`
	}
	fake.on("POST", "/api/v1/deploy/deploy-1/service", 200, `{"serviceId":"service-1","status":"pending"}`)
	fake.on("POST", "/api/v1/projects/project-p/ingresses", 200, `{"ingressId":"ingress-1","host":"brave-blue-fox.example.org","status":"active"}`)
	fake.on("PUT", "/api/v1/projects/project-p/ingresses/ingress-1", 200, `{}`)
	fake.on("POST", "/api/v1/projects/project-p/ingresses/ingress-1/apply", 200, `{}`)
	fake.sequence("GET", "/api/v1/projects/project-p/ingresses/ingress-1", `{"ingressId":"ingress-1","host":"brave-blue-fox.example.org","status":"applying"}`, `{"ingressId":"ingress-1","host":"brave-blue-fox.example.org","status":"active"}`)
	outcome := run(testingT, fake, "", nil, "publish", "deploy-1", "--port", "8080", "--project", "app", "--json")
	if outcome.code != 0 {
		testingT.Fatalf("成功のはず: %d %q", outcome.code, outcome.stderr)
	}
	var published map[string]string
	if json.Unmarshal([]byte(outcome.stdout), &published) != nil || published["url"] != "https://brave-blue-fox.example.org/" || published["ingressId"] != "ingress-1" || published["serviceId"] != "service-1" {
		testingT.Fatalf("公開の結果が違う: %s", outcome.stdout)
	}
	// ルールが、Service とポートを指している。
	if body := fake.find("PUT", "/api/v1/projects/project-p/ingresses/ingress-1")[0].Body; !strings.Contains(body, `"serviceId":"service-1"`) || !strings.Contains(body, `"port":8080`) || !strings.Contains(body, `"path":"/"`) {
		testingT.Fatalf("ルールが違う: %s", body)
	}
	// Service に無いポートを指定すると、状態に合わない(5)。
	wrongPort := run(testingT, fake, "", nil, "publish", "deploy-1", "--port", "9999", "--project", "app", "--json")
	if wrongPort.code != cli.ExitConflict {
		testingT.Fatalf("ポートが無ければ 5 のはず: %d %q", wrongPort.code, wrongPort.stderr)
	}
}

// TestAPICommand は、api コマンドの、パスの補い、JSON の確認、ページ集めを確認する。
func TestAPICommand(testingT *testing.T) {
	// いくつかの API を用意する。
	fake := newFakeAPI(testingT)
	fake.on("PUT", "/api/v1/deploy/d1/tags", 200, `{"ok":true}`)
	fake.on("GET", "/api/v1/projects/p1/tags", 200, `{"tags":[{"tag":"web","count":1}],"nextCursor":null}`)
	fake.on("DELETE", "/api/v1/deploy/d1", 200, ``)
	// /api/v1 を省いたパスと、JSON のボディ。
	outcome := run(testingT, fake, "", nil, "api", "PUT", "/deploy/d1/tags", "-d", `{"tags":["web"]}`)
	if outcome.code != 0 || !strings.Contains(outcome.stdout, `"ok"`) || fake.find("PUT", "/api/v1/deploy/d1/tags")[0].Body != `{"tags":["web"]}` {
		testingT.Fatalf("PUT が通るはず: %d %q", outcome.code, outcome.stdout)
	}
	// 標準入力と、ファイルから。
	if outcome := run(testingT, fake, `{"tags":["a"]}`, nil, "api", "PUT", "/deploy/d1/tags", "-d", "-"); outcome.code != 0 {
		testingT.Fatalf("標準入力から送れるはず: %d", outcome.code)
	}
	// 正しくない JSON は、送らずに、使い方の間違い。
	before := len(fake.find("PUT", "/api/v1/deploy/d1/tags"))
	if outcome := run(testingT, fake, "", nil, "api", "PUT", "/deploy/d1/tags", "-d", "{bad"); outcome.code != cli.ExitUsage || len(fake.find("PUT", "/api/v1/deploy/d1/tags")) != before {
		testingT.Fatalf("2 のはず: %d", outcome.code)
	}
	// 知らないメソッド。
	if outcome := run(testingT, fake, "", nil, "api", "TRACE", "/x"); outcome.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", outcome.code)
	}
	// --paginate は、配列で返る。空の応答は、{} になる。
	if outcome := run(testingT, fake, "", nil, "api", "GET", "/projects/p1/tags", "--paginate"); outcome.code != 0 || !strings.Contains(outcome.stdout, `"web"`) {
		testingT.Fatalf("配列で返るはず: %q", outcome.stdout)
	}
	if outcome := run(testingT, fake, "", nil, "api", "DELETE", "/deploy/d1"); outcome.code != 0 || strings.TrimSpace(outcome.stdout) != "{}" {
		testingT.Fatalf("空の応答は {} のはず: %q", outcome.stdout)
	}
	// 別の入口(/auth/ など)は、そのまま。
	fake.on("GET", "/auth/.well-known/jwks.json", 200, `{"keys":[]}`)
	if outcome := run(testingT, fake, "", nil, "api", "GET", "/auth/.well-known/jwks.json"); outcome.code != 0 {
		testingT.Fatalf("/auth/ は、そのまま呼べるはず: %d", outcome.code)
	}
}

// TestLoginWhoamiLogout は、login が設定を 0600 で保存し、whoami が使え、logout が消すことを確認する。
func TestLoginWhoamiLogout(testingT *testing.T) {
	// 接続できる偽の API。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/projects", 200, `{"projects":[],"nextCursor":null}`)
	configPath := filepath.Join(testingT.TempDir(), "sub", "config.json")
	environment := map[string]string{"LAUNCHS_CONFIG": configPath}
	// トークンを標準入力から渡して、保存する(環境変数の接続先は、使わない)。
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdin: strings.NewReader("lkt_saved\n"), Stdout: &stdout, Stderr: &stderr, Getenv: func(name string) string { return environment[name] }, Version: "test"}
	if code := RunContext(context.Background(), []string{"login", "--url", fake.server.URL, "--token-stdin", "--json"}, env); code != 0 {
		testingT.Fatalf("login は成功のはず: %d %q", code, stderr.String())
	}
	info, statError := os.Stat(configPath)
	if statError != nil || info.Mode().Perm() != 0o600 {
		testingT.Fatalf("設定ファイルは 0600 のはず: %v %v", info, statError)
	}
	// 保存した設定で、whoami が使える(環境変数の指定なし)。保存したトークンが、送られる。
	stdout.Reset()
	env.Stdout = &stdout
	if code := RunContext(context.Background(), []string{"whoami", "--json"}, env); code != 0 || !strings.Contains(stdout.String(), "API トークン") || strings.Contains(stdout.String(), "lkt_saved") {
		testingT.Fatalf("whoami が使えて、トークンは出ないはず: %d %q", code, stdout.String())
	}
	if requests := fake.find("GET", "/api/v1/projects"); requests[len(requests)-1].Auth != "Bearer lkt_saved" {
		testingT.Fatalf("保存したトークンが送られるはず: %q", requests[len(requests)-1].Auth)
	}
	// logout で、ファイルが消える。
	if code := RunContext(context.Background(), []string{"logout", "--json"}, env); code != 0 {
		testingT.Fatalf("logout は成功のはず: %d", code)
	}
	if _, statError := os.Stat(configPath); !os.IsNotExist(statError) {
		testingT.Fatalf("設定ファイルは消えるはず: %v", statError)
	}
	// 接続できない・トークンが無効なときは、保存しない。
	bad := newFakeAPI(testingT)
	bad.on("GET", "/api/v1/projects", 401, `{"error":{"code":"unauthorized","message":"無効"}}`)
	environment["LAUNCHS_CONFIG"] = filepath.Join(testingT.TempDir(), "config2.json")
	env.Stdin = strings.NewReader("lkt_bad")
	if code := RunContext(context.Background(), []string{"login", "--url", bad.server.URL, "--token-stdin", "--json"}, env); code != cli.ExitAuth {
		testingT.Fatalf("無効なトークンは 3 のはず: %d", code)
	}
	if _, statError := os.Stat(environment["LAUNCHS_CONFIG"]); !os.IsNotExist(statError) {
		testingT.Fatal("無効なトークンは、保存しないはず")
	}
}

// TestLoginPositionalURLAndNoPrompt は、login が、URL を位置引数で受けること(パスつきでも、接続先だけにそろえる)、
// 標準入力が端末でないとき(AI、スクリプト)は、聞かずに、使い方のエラーで終わること、危ない接続先を断ることを確認する。
func TestLoginPositionalURLAndNoPrompt(testingT *testing.T) {
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/projects", 200, `{"projects":[],"nextCursor":null}`)
	environment := map[string]string{"LAUNCHS_CONFIG": filepath.Join(testingT.TempDir(), "config.json")}
	var stdout, stderr bytes.Buffer
	env := cli.Env{Stdin: strings.NewReader("lkt_pos\n"), Stdout: &stdout, Stderr: &stderr, Getenv: func(name string) string { return environment[name] }, Version: "test"}
	// 位置引数の URL(末尾のパスは、捨てられる)。保存された URL は、接続先だけ。
	if code := RunContext(context.Background(), []string{"login", fake.server.URL + "/auth/login", "--token-stdin", "--json"}, env); code != 0 {
		testingT.Fatalf("位置引数の URL で login できるはず: %d %q", code, stderr.String())
	}
	if saved, readError := os.ReadFile(environment["LAUNCHS_CONFIG"]); readError != nil || !strings.Contains(string(saved), `"url": "`+fake.server.URL+`"`) {
		testingT.Fatalf("接続先だけが保存されるはず: %s %v", saved, readError)
	}
	// トークンが無く、標準入力が端末でないときは、聞かずに、使い方のエラー(2)。
	stderr.Reset()
	env.Stdin = strings.NewReader("")
	if code := RunContext(context.Background(), []string{"login", fake.server.URL, "--json"}, env); code != cli.ExitUsage || strings.Contains(stderr.String(), "貼り付けても") {
		testingT.Fatalf("聞かずに使い方のエラーのはず: %d %q", code, stderr.String())
	}
	// 外への http:// は、断る(トークンを、平文で送らないため)。
	env.Stdin = strings.NewReader("lkt_x")
	if code := RunContext(context.Background(), []string{"login", "http://www.shconn.org", "--token-stdin", "--json"}, env); code != cli.ExitUsage {
		testingT.Fatalf("外への http は使い方のエラーのはず: %d", code)
	}
}

// TestGuide は、guide が、AI 向けの本文を返し、知らない話題は使い方の間違いになることを確認する。
func TestGuide(testingT *testing.T) {
	// 既定は agent。
	outcome := run(testingT, nil, "", nil, "guide")
	if outcome.code != 0 || !strings.Contains(outcome.stdout, "AI エージェント向けの基本") || !strings.Contains(outcome.stdout, "--json") {
		testingT.Fatalf("基本のガイドが出るはず: %d", outcome.code)
	}
	// JSON では、話題の一覧と本文が入る。
	asJSON := run(testingT, nil, "", nil, "guide", "workflows", "--json")
	var parsed struct {
		Topic   string `json:"topic"`
		Content string `json:"content"`
		Topics  []struct {
			Name string `json:"name"`
		} `json:"topics"`
	}
	if asJSON.code != 0 || json.Unmarshal([]byte(asJSON.stdout), &parsed) != nil || parsed.Topic != "workflows" || !strings.Contains(parsed.Content, "launchs publish") || len(parsed.Topics) != 4 {
		testingT.Fatalf("JSON のガイドが違う: %q", asJSON.stdout)
	}
	// all は、全部。
	if all := run(testingT, nil, "", nil, "guide", "all"); all.code != 0 || !strings.Contains(all.stdout, "API の早見表") || !strings.Contains(all.stdout, "うまくいかないとき") {
		testingT.Fatalf("全部が出るはず: %d", all.code)
	}
	if unknown := run(testingT, nil, "", nil, "guide", "nothing"); unknown.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", unknown.code)
	}
}

// TestLogsAndMetrics は、ログが、Pod を決めて、続きを読み、最後の行だけを出せることを確認する。
func TestLogsAndMetrics(testingT *testing.T) {
	// deploy の詳細(Pod)と、2 ページ分のログ。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/deploy/deploy-1", 200, `{"logPods":[{"podId":"pod-1"}]}`)
	fake.handlers["GET /api/v1/deploy/deploy-1/logs"] = func(request recorded) (int, string) {
		switch {
		case strings.Contains(request.Query, "since=3"):
			return 200, `{"logs":"","nextSince":3}`
		case strings.Contains(request.Query, "since=2"):
			return 200, `{"logs":"line3\n","nextSince":3}`
		}
		return 200, `{"logs":"line1\nline2\n","nextSince":2}`
	}
	fake.on("GET", "/api/v1/deploy/deploy-1/metrics", 200, `{"samples":[]}`)
	outcome := run(testingT, fake, "", nil, "deploys", "logs", "deploy-1", "--tail", "2", "--json")
	var parsed struct {
		PodID string `json:"podId"`
		Logs  string `json:"logs"`
	}
	if outcome.code != 0 || json.Unmarshal([]byte(outcome.stdout), &parsed) != nil || parsed.PodID != "pod-1" || parsed.Logs != "line2\nline3\n" {
		testingT.Fatalf("最後の 2 行が出るはず: %d %q", outcome.code, outcome.stdout)
	}
	if outcome := run(testingT, fake, "", nil, "deploys", "metrics", "deploy-1", "--range", "6h"); outcome.code != 0 || !strings.Contains(fake.find("GET", "/api/v1/deploy/deploy-1/metrics")[0].Query, "range=6h") {
		testingT.Fatalf("期間が送られるはず: %d", outcome.code)
	}
}

// TestTemplatesApplyAndQuota は、テンプレートの適用が、変数を送ることを確認する。
func TestTemplatesApplyAndQuota(testingT *testing.T) {
	// プロジェクトと、テンプレートの適用。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/projects", 200, `{"projects":[{"projectId":"project-p","name":"app"}],"nextCursor":null}`)
	fake.on("POST", "/api/v1/projects/project-p/templates/postgres/apply", 200, `{"applyId":"apply-1","version":"1.0.0","values":{"database":"app"}}`)
	fake.on("GET", "/api/v1/quota", 200, `{"deploys":{"limit":20,"used":1}}`)
	outcome := run(testingT, fake, "", nil, "templates", "apply", "postgres", "--set", "database=app", "--set", "storage=2048", "--project", "app", "--json")
	if outcome.code != 0 || !strings.Contains(outcome.stdout, "apply-1") {
		testingT.Fatalf("適用が受け付けられるはず: %d %q", outcome.code, outcome.stderr)
	}
	var body struct {
		Values map[string]string `json:"values"`
	}
	if json.Unmarshal([]byte(fake.find("POST", "/api/v1/projects/project-p/templates/postgres/apply")[0].Body), &body) != nil || body.Values["database"] != "app" || body.Values["storage"] != "2048" {
		testingT.Fatal("変数が送られるはず")
	}
	if outcome := run(testingT, fake, "", nil, "templates", "apply", "postgres", "--set", "bad", "--project", "app"); outcome.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", outcome.code)
	}
	if outcome := run(testingT, fake, "", nil, "quota"); outcome.code != 0 || !strings.Contains(outcome.stdout, "limit") {
		testingT.Fatalf("quota が出るはず: %d", outcome.code)
	}
}

// TestForwardCommand は、forward のコマンドが、{port} の置き換え、環境変数、終了コードの引き継ぎをすることを確認する。
func TestForwardCommand(testingT *testing.T) {
	// つなげるかの事前の確認があるので、WebSocket を受け入れる、偽の tunnel を立てる。
	environment := map[string]string{"LAUNCHS_URL": fakeTunnel(testingT, 0), "LAUNCHS_TOKEN": "lkt_x"}
	// {port} が数に置き換わり、環境変数にも入る。コマンドが成功すれば、0。
	script := `test "$1" -gt 0 && test "$LAUNCHS_FORWARD_PORT" = "$1" && test "$LAUNCHS_FORWARD_HOST" = 127.0.0.1`
	if outcome := run(testingT, nil, "", environment, "--json", "forward", "deploy-1", "3306", "--", "sh", "-c", script, "_", "{port}"); outcome.code != 0 {
		testingT.Fatalf("成功のはず: %d %q", outcome.code, outcome.stderr)
	}
	// コマンドの終了コードが、そのまま、CLI の終了コードになる。
	outcome := run(testingT, nil, "", environment, "--json", "forward", "deploy-1", "3306", "--", "sh", "-c", "exit 3")
	if outcome.code != 3 || errorKind(testingT, outcome.stderr) != "command_failed" {
		testingT.Fatalf("終了コード 3 が引き継がれるはず: %d %q", outcome.code, outcome.stderr)
	}
	// 待ち受けを始めたことが、JSON で出る(1 つ目の出力)。
	if outcome := run(testingT, nil, "", environment, "--json", "forward", "deploy-1", "13306:3306", "--", "true"); !strings.Contains(outcome.stdout, `"event": "listening"`) || !strings.Contains(outcome.stdout, `"remotePort": 3306`) {
		testingT.Fatalf("listening の JSON が出るはず: %q", outcome.stdout)
	}
	// 実行できないコマンドは、使い方の間違い。ポートの書き方の間違いも。
	if outcome := run(testingT, nil, "", environment, "forward", "deploy-1", "3306", "--", "/nonexistent/command"); outcome.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", outcome.code)
	}
	for _, port := range []string{"abc", "0", "70000", "1:abc"} {
		if outcome := run(testingT, nil, "", environment, "forward", "deploy-1", port); outcome.code != cli.ExitUsage {
			testingT.Errorf("%s は 2 のはず: %d", port, outcome.code)
		}
	}
}

// TestSkillsInstall は、スキルが、指定の場所に置かれ、2 回目は最新と分かり、違う内容は --force が要り、削除できることを確認する。
func TestSkillsInstall(testingT *testing.T) {
	// 置き場は、一時フォルダ(--dir)。
	base := filepath.Join(testingT.TempDir(), "skills")
	outcome := run(testingT, nil, "", nil, "skills", "install", "--dir", base, "--json")
	if outcome.code != 0 {
		testingT.Fatalf("成功のはず: %d %q", outcome.code, outcome.stderr)
	}
	// SKILL.md は、frontmatter(名前と説明)で始まり、資料が references に置かれる。
	skill, readError := os.ReadFile(filepath.Join(base, "launchs", "SKILL.md"))
	if readError != nil || !strings.HasPrefix(string(skill), "---\nname: launchs\ndescription: ") || !strings.Contains(string(skill), "--yes") {
		testingT.Fatalf("SKILL.md が置かれるはず: %v", readError)
	}
	for _, name := range []string{"agent", "workflows", "api", "troubleshooting"} {
		if _, statError := os.Stat(filepath.Join(base, "launchs", "references", name+".md")); statError != nil {
			testingT.Errorf("references/%s.md が置かれるはず: %v", name, statError)
		}
	}
	// 手順ごとの 3 つのスキルも、置かれる(名前と説明の frontmatter つき)。
	for _, name := range []string{"launchs-assess", "launchs-deploy", "launchs-ops"} {
		content, stepError := os.ReadFile(filepath.Join(base, name, "SKILL.md"))
		if stepError != nil || !strings.HasPrefix(string(content), "---\nname: "+name+"\ndescription: ") {
			testingT.Errorf("%s/SKILL.md が置かれるはず: %v", name, stepError)
		}
	}
	// 2 回目は、最新(何も書き換えない)。
	again := run(testingT, nil, "", nil, "skills", "install", "--dir", base, "--json")
	if again.code != 0 || !strings.Contains(again.stdout, `"upToDate": true`) {
		testingT.Fatalf("最新と分かるはず: %d %q", again.code, again.stdout)
	}
	// 内容を変えると、--force が無ければ断り(5)、--force なら上書きする。
	edited := filepath.Join(base, "launchs", "SKILL.md")
	if writeError := os.WriteFile(edited, []byte("my own notes"), 0o644); writeError != nil {
		testingT.Fatal(writeError)
	}
	if refused := run(testingT, nil, "", nil, "skills", "install", "--dir", base, "--json"); refused.code != cli.ExitConflict {
		testingT.Fatalf("5 のはず: %d", refused.code)
	}
	if content, _ := os.ReadFile(edited); string(content) != "my own notes" {
		testingT.Fatal("断ったときは、書き換えないはず")
	}
	if forced := run(testingT, nil, "", nil, "skills", "install", "--dir", base, "--force", "--json"); forced.code != 0 {
		testingT.Fatalf("--force で上書きできるはず: %d", forced.code)
	}
	if content, _ := os.ReadFile(edited); !strings.HasPrefix(string(content), "---\nname: launchs") {
		testingT.Fatal("上書きされるはず")
	}
	// 既定(user)は、HOME の下の .claude/skills(CLAUDE_CONFIG_DIR があれば、その下)。
	home := testingT.TempDir()
	if installed := run(testingT, nil, "", map[string]string{"HOME": home}, "skills", "install"); installed.code != 0 {
		testingT.Fatalf("user に置けるはず: %d %q", installed.code, installed.stderr)
	}
	if _, statError := os.Stat(filepath.Join(home, ".claude", "skills", "launchs-assess", "SKILL.md")); statError != nil {
		testingT.Fatalf("~/.claude/skills/launchs に置かれるはず: %v", statError)
	}
	// 削除は、置いたファイルだけ。他のファイルがあれば、フォルダは残る。
	other := filepath.Join(base, "launchs", "mine.txt")
	_ = os.WriteFile(other, []byte("x"), 0o644)
	if removed := run(testingT, nil, "", nil, "skills", "uninstall", "--dir", base, "--json"); removed.code != 0 {
		testingT.Fatalf("成功のはず: %d", removed.code)
	}
	if _, statError := os.Stat(edited); !os.IsNotExist(statError) {
		testingT.Fatal("SKILL.md は消えるはず")
	}
	if _, statError := os.Stat(other); statError != nil {
		testingT.Fatal("他のファイルは残るはず")
	}
	// 不正な scope は、使い方の間違い。show は、本文を出す。
	if bad := run(testingT, nil, "", nil, "skills", "install", "--scope", "world"); bad.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", bad.code)
	}
	if shown := run(testingT, nil, "", nil, "skills", "show"); shown.code != 0 || !strings.HasPrefix(shown.stdout, "---\nname: launchs") {
		testingT.Fatalf("本文が出るはず: %d", shown.code)
	}
	// 名前を指定して、手順ごとのスキルも出せる。無い名前は、使い方の間違い。
	if shown := run(testingT, nil, "", nil, "skills", "show", "launchs-assess"); shown.code != 0 || !strings.HasPrefix(shown.stdout, "---\nname: launchs-assess") {
		testingT.Fatalf("assess が出るはず: %d", shown.code)
	}
	if missing := run(testingT, nil, "", nil, "skills", "show", "nothing"); missing.code != cli.ExitUsage {
		testingT.Fatalf("2 のはず: %d", missing.code)
	}
}

// TestHelpShowsDocsLinks は、help にドキュメントのリンクが出ることと、コマンドの一覧(JSON)に docs が入ることを確認する。
func TestHelpShowsDocsLinks(testingT *testing.T) {
	// 全体の help に、はじめてのデプロイのリンクが出る。
	root := run(testingT, nil, "", nil, "help")
	if root.code != 0 || !strings.Contains(root.stdout, "https://launchs-org.github.io/v2/first-deploy.html") {
		testingT.Fatalf("全体の help に、リンクが出るはず: %q", root.stdout)
	}
	// コマンドの help に、関係するページが出る。
	forward := run(testingT, nil, "", nil, "help", "forward")
	if !strings.Contains(forward.stdout, "connect.html") {
		testingT.Fatalf("forward の help に connect が出るはず: %q", forward.stdout)
	}
	// 一覧の JSON に、docs が入る。
	catalog := run(testingT, nil, "", nil, "commands", "--json")
	if catalog.code != 0 || !strings.Contains(catalog.stdout, `"docs"`) {
		testingT.Fatalf("docs が入るはず: %q", catalog.stdout)
	}
}

// TestSkillsInstallWindowsHome は、HOME が無くても(Windows)、USERPROFILE の下に、スキルが置かれることを確認する。
func TestSkillsInstallWindowsHome(testingT *testing.T) {
	// HOME を空にして、USERPROFILE だけを渡す。
	profile := testingT.TempDir()
	outcome := run(testingT, nil, "", map[string]string{"HOME": "", "USERPROFILE": profile}, "skills", "install")
	if outcome.code != 0 {
		testingT.Fatalf("USERPROFILE の下に置けるはず: %d %q", outcome.code, outcome.stderr)
	}
	if _, statError := os.Stat(filepath.Join(profile, ".claude", "skills", "launchs-deploy", "SKILL.md")); statError != nil {
		testingT.Fatalf("置かれるはず: %v", statError)
	}
}

// fakeTunnel は、偽の tunnel を立てて、その URL を返す。status が 0 なら、WebSocket を受け入れる。それ以外なら、その状態で断る。
//
// 引数:
//   - testingT: テスト。
//   - status: 断るときの HTTP の状態(0 なら、受け入れる)。
//
// 戻り値:
//   - 偽の tunnel の URL。
func fakeTunnel(testingT *testing.T, status int) string {
	// 受け入れるか、状態で断る。
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if status != 0 {
			writer.WriteHeader(status)
			_, _ = writer.Write([]byte("refused"))
			return
		}
		connection, acceptError := websocket.Accept(writer, request, &websocket.AcceptOptions{Subprotocols: []string{"launchs.tunnel.v1"}})
		if acceptError != nil {
			return
		}
		// 相手が閉じるまで、読み続ける。
		_, _, _ = connection.Read(request.Context())
		_ = connection.Close(websocket.StatusNormalClosure, "")
	}))
	testingT.Cleanup(server.Close)
	return server.URL
}

// TestForwardExplainsFailure は、forward がつなげないとき、待ち受けを始めずに、理由と終了コードで知らせることを確認する。
func TestForwardExplainsFailure(testingT *testing.T) {
	// 状態ごとの、終了コードと kind。
	cases := []struct {
		status int
		code   int
		kind   string
	}{
		{http.StatusForbidden, cli.ExitAuth, "forbidden"},
		{http.StatusUnauthorized, cli.ExitAuth, "unauthorized"},
		{http.StatusNotFound, cli.ExitNotFound, "not_found"},
		{http.StatusConflict, cli.ExitConflict, "conflict"},
		{http.StatusServiceUnavailable, cli.ExitUnavailable, "service_unavailable"},
	}
	for _, testCase := range cases {
		environment := map[string]string{"LAUNCHS_URL": fakeTunnel(testingT, testCase.status), "LAUNCHS_TOKEN": "lkt_x"}
		outcome := run(testingT, nil, "", environment, "--json", "forward", "deploy-1", "3306", "--", "true")
		if outcome.code != testCase.code || errorKind(testingT, outcome.stderr) != testCase.kind {
			testingT.Errorf("%d は、終了コード %d、kind %s のはず: %d %q", testCase.status, testCase.code, testCase.kind, outcome.code, outcome.stderr)
		}
		// 待ち受けは、始めていない。
		if strings.Contains(outcome.stdout, "listening") {
			testingT.Errorf("%d: 待ち受けを始めないはず: %q", testCase.status, outcome.stdout)
		}
	}
	// 権限が足りないときの説明に、shell と whoami が出る。
	environment := map[string]string{"LAUNCHS_URL": fakeTunnel(testingT, http.StatusForbidden), "LAUNCHS_TOKEN": "lkt_x"}
	outcome := run(testingT, nil, "", environment, "forward", "deploy-1", "3306")
	if !strings.Contains(outcome.stderr, "shell") || !strings.Contains(outcome.stderr, "whoami") {
		testingT.Errorf("shell と whoami の案内が出るはず: %q", outcome.stderr)
	}
}

// TestWhoamiShowsScope は、API トークンの権限(scope)、対象、期限が、whoami に出ることと、forward できるかが分かることを確認する。
func TestWhoamiShowsScope(testingT *testing.T) {
	// 偽の API(/projects に答える)と、署名の無い、見せかけの API トークン(中身だけ読む)。
	fake := newFakeAPI(testingT)
	fake.on("GET", "/api/v1/projects", 200, `{"items":[]}`)
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"scope":["write"],"deploys":["deploy-1"],"projects":[],"exp":1800000000}`))
	token := "lkt_aaa." + payload + ".bbb"
	environment := map[string]string{"LAUNCHS_URL": fake.server.URL, "LAUNCHS_TOKEN": token}
	outcome := run(testingT, nil, "", environment, "whoami", "--json")
	if outcome.code != 0 || !strings.Contains(outcome.stdout, `"canForward": false`) || !strings.Contains(outcome.stdout, `"write"`) || !strings.Contains(outcome.stdout, `"expiresAt"`) {
		testingT.Fatalf("scope と canForward が出るはず: %d %q %q", outcome.code, outcome.stdout, outcome.stderr)
	}
	// 人向けの出力には、forward できない理由が出る。shell を持つなら、canForward は true。
	text := run(testingT, nil, "", environment, "whoami")
	if !strings.Contains(text.stdout, "権限(scope): write") || !strings.Contains(text.stdout, "forward") {
		testingT.Errorf("人向けの出力に、権限と forward の案内が出るはず: %q", text.stdout)
	}
	shell := base64.RawURLEncoding.EncodeToString([]byte(`{"scope":["shell"]}`))
	environment["LAUNCHS_TOKEN"] = "lkt_aaa." + shell + ".bbb"
	if both := run(testingT, nil, "", environment, "whoami", "--json"); !strings.Contains(both.stdout, `"canForward": true`) {
		testingT.Errorf("shell なら、canForward は true のはず: %q", both.stdout)
	}
}
