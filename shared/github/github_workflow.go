package github

import (
	_ "embed"
	"errors"
	"regexp"
	"slices"
	"strings"
)

// ManagedMarker は、launchs が作った workflow であることを示す、先頭の印。
const ManagedMarker = "# launchs-managed:"

// workflowTemplate は、差し込む workflow の雛形。
//
//go:embed workflow_template.yml
var workflowTemplate string

// BuildMethod は、イメージの作り方。
type BuildMethod string

const (
	// BuildMethodDockerfile は、Dockerfile を使う。
	BuildMethodDockerfile BuildMethod = "dockerfile"
	// BuildMethodRailpack は、railpack に自動で判定させる。
	BuildMethodRailpack BuildMethod = "railpack"
)

// ErrInvalidBuildChoice は、選択が、実際の構成に合わないときのエラー。
var ErrInvalidBuildChoice = errors.New("ビルドの方法の選択が、正しくありません")

// safePathPattern は、workflow に埋め込んでも安全なパスの文字。引用符、$、改行などは含めない。
var safePathPattern = regexp.MustCompile(`^[A-Za-z0-9._@+/ -]+$`)

// unsafeBranchCharacters は、workflow の文字列に埋め込めないブランチ名の文字。
// 引用符などに加え、branches の指定でパターンと解釈される文字(* ? [ ] ! +)も断る。
const unsafeBranchCharacters = "\"'\\$`\n*?[]!+"

// BuildChoice は、利用者が選んだ、ビルドの方法。
type BuildChoice struct {
	// Method は、作り方。
	Method BuildMethod
	// Context は、ビルドするフォルダー(直下は ".")。
	Context string
	// Dockerfile は、Method が Dockerfile のときの、ファイルのパス。
	Dockerfile string
	// NotifyBaseURL は、ビルドの終わりを知らせる launchs の公開 URL。空なら、知らせない。
	NotifyBaseURL string
}

// notifyURLPattern は、workflow に埋め込んでも安全な、知らせ先の URL の形。
var notifyURLPattern = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(:[0-9]+)?$`)

// idTokenPermission は、OIDC の token を求めるための権限。
const idTokenPermission = "      id-token: write\n"

// notifyStep は、ビルドの終わり(失敗も含む)を、秘密を置かずに、GitHub が署名した token を添えて知らせる工程。
// 知らせに失敗しても、ビルドは失敗にしない(launchs は、定期的な確認でも気づく)。
const notifyStep = `      - name: notify
        if: always()
        continue-on-error: true
        env:
          LAUNCHS_URL: '__NOTIFY_URL__'
        run: |
          token="$(curl -fsS --max-time 20 -H "Authorization: bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" "${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=${LAUNCHS_URL}" | jq -r .value)"
          curl -fsS --max-time 20 -X POST -H "Authorization: Bearer ${token}" "${LAUNCHS_URL}/api/v1/github/hooks/build"
`

// containsPath は、指定の種類の項目に、そのパスがあるかを返す。
//
// 引数:
//   - entries: 構成の一覧。
//   - entryType: blob か tree。
//   - path: 探すパス。
//
// 戻り値:
//   - あれば true。
func containsPath(entries []TreeEntry, entryType string, path string) bool {
	// 種類とパスが、両方一致するものを探す。
	return slices.ContainsFunc(entries, func(entry TreeEntry) bool { return entry.Type == entryType && entry.Path == path })
}

// RenderWorkflow は、選択を確かめて、差し込む workflow を作る。
//
// 引数:
//   - repository: 対象のリポジトリ。
//   - entries: リポジトリの実際の構成(画面の値は、信用しない)。
//   - choice: 利用者の選択。
//
// 戻り値:
//   - workflow の内容。構成に無いパス、危ない文字、知らない作り方は ErrInvalidBuildChoice。
func RenderWorkflow(repository Repository, entries []TreeEntry, choice BuildChoice) (string, error) {
	// ブランチ名は、YAML の文字列に埋め込む。
	branch := repository.TargetBranch()
	if branch == "" || strings.ContainsAny(branch, unsafeBranchCharacters) {
		return "", ErrInvalidBuildChoice
	}
	// フォルダーは、直下か、実在するもの。
	buildContext := "."
	if choice.Context != "." {
		if !safePathPattern.MatchString(choice.Context) || !containsPath(entries, "tree", choice.Context) {
			return "", ErrInvalidBuildChoice
		}
		// "./" で始めて、コマンドのオプションと解釈されないようにする。
		buildContext = "./" + choice.Context
	}
	// 作り方ごとに、Dockerfile を決める。
	dockerfile := ""
	switch choice.Method {
	case BuildMethodRailpack:
		// railpack は、Dockerfile を使わない。
	case BuildMethodDockerfile:
		// 実在するファイルだけを認める。
		if !safePathPattern.MatchString(choice.Dockerfile) || !containsPath(entries, "blob", choice.Dockerfile) {
			return "", ErrInvalidBuildChoice
		}
		dockerfile = "./" + choice.Dockerfile
	default:
		return "", ErrInvalidBuildChoice
	}
	// 知らせ先があるときだけ、権限と工程を足す。
	permission, notify := "", ""
	if choice.NotifyBaseURL != "" {
		if !notifyURLPattern.MatchString(choice.NotifyBaseURL) {
			return "", ErrInvalidBuildChoice
		}
		permission, notify = idTokenPermission, strings.ReplaceAll(notifyStep, "__NOTIFY_URL__", choice.NotifyBaseURL)
	}
	// 1 回の走査で置き換えるので、埋め込んだ値が、さらに置き換わることはない。
	replacer := strings.NewReplacer("__BRANCH__", branch, "__METHOD__", string(choice.Method), "__CONTEXT__", buildContext, "__DOCKERFILE__", dockerfile, "__ID_TOKEN_PERMISSION__", permission, "__NOTIFY_STEP__", notify)
	// 作った内容を返す。
	return replacer.Replace(workflowTemplate), nil
}
