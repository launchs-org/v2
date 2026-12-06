package github

import (
	"path"
	"slices"
	"strings"
)

// folderKinds は、ファイル名から、そのフォルダーの種類を推測する表。
var folderKinds = map[string]string{
	"package.json": "Node.js", "go.mod": "Go", "requirements.txt": "Python", "pyproject.toml": "Python",
	"composer.json": "PHP", "Gemfile": "Ruby", "Cargo.toml": "Rust", "pom.xml": "Java", "index.html": "静的サイト",
}

// ignoredFolders は、選ぶ対象にしないフォルダーの名前。
var ignoredFolders = []string{"node_modules", "vendor", ".git", ".github"}

// Folder は、ビルドの対象に選べるフォルダー。
type Folder struct {
	// Path は、直下からのパス(直下は ".")。
	Path string
	// Kinds は、見つかった種類(言語、Dockerfile)。
	Kinds []string
}

// Source は、画面で選ぶための、リポジトリの構成。
type Source struct {
	// Folders は、選べるフォルダー(直下が先頭で、親の直後に子)。
	Folders []Folder
	// Dockerfiles は、Dockerfile のパス。
	Dockerfiles []string
}

// ignoredPath は、選ぶ対象にしないパスかを返す。
//
// 引数:
//   - entryPath: 調べるパス。
//
// 戻り値:
//   - 危ない文字を含むか、依存の置き場や隠しフォルダーなら true。
func ignoredPath(entryPath string) bool {
	// workflow に埋め込めない文字を含むものは、選ばせない。
	if !safePathPattern.MatchString(entryPath) {
		return true
	}
	// 途中のフォルダーも含めて調べる。
	return slices.ContainsFunc(strings.Split(entryPath, "/"), func(part string) bool { return slices.Contains(ignoredFolders, part) })
}

// isDockerfile は、ファイル名が Dockerfile のものかを返す。
//
// 引数:
//   - name: ファイル名。
//
// 戻り値:
//   - Dockerfile なら true。
func isDockerfile(name string) bool {
	// 大文字と小文字は区別しない。
	lower := strings.ToLower(name)
	// よくある 3 つの形。
	return lower == "dockerfile" || strings.HasPrefix(lower, "dockerfile.") || strings.HasSuffix(lower, ".dockerfile")
}

// comparePaths は、直下を先頭にし、親の直後に子が来る順に比べる。
//
// 引数:
//   - left, right: 比べるパス。
//
// 戻り値:
//   - slices.SortFunc の形の大小。
func comparePaths(left string, right string) int {
	// 直下は、常に先頭。
	switch {
	case left == right:
		return 0
	case left == ".":
		return -1
	case right == ".":
		return 1
	}
	// "/" を最小の文字として比べる。
	return strings.Compare(strings.ReplaceAll(left, "/", "\x00"), strings.ReplaceAll(right, "/", "\x00"))
}

// AnalyzeSource は、構成の一覧から、フォルダーと Dockerfile を組み立てる。
//
// 引数:
//   - entries: Tree で取得した一覧。
//
// 戻り値:
//   - 画面で選ぶための構成。
func AnalyzeSource(entries []TreeEntry) Source {
	// フォルダーごとの種類。直下は、常にある。
	kinds := map[string][]string{".": {}}
	// 見つかった Dockerfile。
	dockerfiles := []string{}
	// 1 項目ずつ調べる。
	for _, entry := range entries {
		// 対象外は飛ばす。
		if ignoredPath(entry.Path) {
			continue
		}
		// フォルダーは、一覧に加える。
		if entry.Type == "tree" {
			if _, exists := kinds[entry.Path]; !exists {
				kinds[entry.Path] = []string{}
			}
			continue
		}
		// ファイルは、置き場所の種類を決める。
		directory, name := path.Dir(entry.Path), path.Base(entry.Path)
		kind := folderKinds[name]
		if isDockerfile(name) {
			dockerfiles = append(dockerfiles, entry.Path)
			kind = "Dockerfile"
		}
		// 同じ種類は、1 回だけ。
		if kind != "" && !slices.Contains(kinds[directory], kind) {
			kinds[directory] = append(kinds[directory], kind)
		}
	}
	// 名前を並べる。
	names := make([]string, 0, len(kinds))
	for name := range kinds {
		names = append(names, name)
	}
	slices.SortFunc(names, comparePaths)
	// 結果を組み立てる。
	source := Source{Dockerfiles: dockerfiles}
	for _, name := range names {
		source.Folders = append(source.Folders, Folder{Path: name, Kinds: kinds[name]})
	}
	// 組み立てた構成を返す。
	return source
}
