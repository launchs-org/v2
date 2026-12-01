package config

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSaveLoadRemove は、設定が、本人だけが読める権限で保存され、読み戻せ、消せることを確認する。
func TestSaveLoadRemove(testingT *testing.T) {
	// 無いファイルは、空の設定(エラーにならない)。
	path := filepath.Join(testingT.TempDir(), "a", "b", "config.json")
	if loaded, loadError := Load(path); loadError != nil || loaded != (File{}) {
		testingT.Fatalf("無ければ空のはず: %v %v", loaded, loadError)
	}
	// 保存して、読み戻す。権限は、ファイル 0600、フォルダ 0700。
	if saveError := Save(path, File{URL: "https://x", Token: "lkt_t", DefaultProject: "p"}); saveError != nil {
		testingT.Fatal(saveError)
	}
	file, statError := os.Stat(path)
	directory, _ := os.Stat(filepath.Dir(path))
	if statError != nil || file.Mode().Perm() != 0o600 || directory.Mode().Perm() != 0o700 {
		testingT.Fatalf("権限が違う: %v %v", file.Mode(), directory.Mode())
	}
	if loaded, _ := Load(path); loaded.URL != "https://x" || loaded.Token != "lkt_t" || loaded.DefaultProject != "p" {
		testingT.Fatalf("読み戻せるはず: %+v", loaded)
	}
	// 緩い権限で作られていたファイルも、保存し直すと 0600 になる。
	_ = os.Chmod(path, 0o644)
	_ = Save(path, File{URL: "https://y"})
	if file, _ := os.Stat(path); file.Mode().Perm() != 0o600 {
		testingT.Fatalf("0600 に直るはず: %v", file.Mode())
	}
	// 壊れたファイルは、エラー。消せる。無いファイルを消しても、エラーにならない。
	_ = os.WriteFile(path, []byte("{bad"), 0o600)
	if _, loadError := Load(path); loadError == nil {
		testingT.Fatal("壊れていたら、エラーのはず")
	}
	if removeError := Remove(path); removeError != nil {
		testingT.Fatal(removeError)
	}
	if removeError := Remove(path); removeError != nil {
		testingT.Fatalf("無くても、エラーにならないはず: %v", removeError)
	}
}

// TestDefaultPath は、設定ファイルの場所の優先順位を確認する。
func TestDefaultPath(testingT *testing.T) {
	// 環境変数の組み合わせごとに、場所が決まる。
	lookup := func(values map[string]string) func(string) string {
		return func(name string) string { return values[name] }
	}
	if got := DefaultPath(lookup(map[string]string{"LAUNCHS_CONFIG": "/c.json", "XDG_CONFIG_HOME": "/xdg", "HOME": "/h"})); got != "/c.json" {
		testingT.Errorf("LAUNCHS_CONFIG が優先のはず: %s", got)
	}
	if got := DefaultPath(lookup(map[string]string{"XDG_CONFIG_HOME": "/xdg", "HOME": "/h"})); got != "/xdg/launchs/config.json" {
		testingT.Errorf("XDG が次のはず: %s", got)
	}
	if got := DefaultPath(lookup(map[string]string{"HOME": "/h"})); got != "/h/.config/launchs/config.json" {
		testingT.Errorf("HOME が最後のはず: %s", got)
	}
}
