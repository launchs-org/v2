// Package config は、CLI の設定ファイル(接続先とトークン)を読み書きする。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// File は、設定ファイルの中身。
type File struct {
	// URL は、launchs の URL(例: https://launchs.example.com)。
	URL string `json:"url"`

	// Token は、API トークン(lkt_…)かログインのトークン。秘密なので、ファイルの権限は 0600 にする。
	Token string `json:"token"`

	// DefaultProject は、プロジェクトを指定しなかったときに使う、プロジェクトの名前か ID。
	DefaultProject string `json:"defaultProject,omitempty"`
}

// DefaultPath は、設定ファイルの既定の場所を返す。
//
// 優先順位: 環境変数 LAUNCHS_CONFIG、$XDG_CONFIG_HOME/launchs/config.json、~/.config/launchs/config.json。
//
// 引数:
//   - getenv: 環境変数を読む関数。
//
// 戻り値:
//   - 設定ファイルのパス。決められなければ空。
func DefaultPath(getenv func(string) string) string {
	// 環境変数で、場所が指定されていれば、それを使う。
	if explicit := getenv("LAUNCHS_CONFIG"); explicit != "" {
		return explicit
	}
	// XDG の設定の場所があれば、その下。
	if xdg := getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "launchs", "config.json")
	}
	// ホームの下の .config。
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".config", "launchs", "config.json")
	}
	if home, homeError := os.UserHomeDir(); homeError == nil {
		return filepath.Join(home, ".config", "launchs", "config.json")
	}
	return ""
}

// Load は、設定ファイルを読む。ファイルが無いときは、空の設定を返す(エラーにしない)。
//
// 引数:
//   - path: 設定ファイルのパス(空なら、空の設定)。
//
// 戻り値:
//   - 読んだ設定。
//   - 読めない、または、壊れているときのエラー。
func Load(path string) (File, error) {
	// 場所が無いときは、空の設定。
	if path == "" {
		return File{}, nil
	}
	data, readError := os.ReadFile(path)
	if errors.Is(readError, os.ErrNotExist) {
		return File{}, nil
	}
	if readError != nil {
		return File{}, fmt.Errorf("設定ファイルを読めませんでした(%s): %w", path, readError)
	}
	// JSON として読む。
	var file File
	if decodeError := json.Unmarshal(data, &file); decodeError != nil {
		return File{}, fmt.Errorf("設定ファイルが壊れています(%s): %w", path, decodeError)
	}
	return file, nil
}

// Save は、設定ファイルを書く(フォルダは 0700、ファイルは 0600)。
//
// 引数:
//   - path: 設定ファイルのパス。
//   - file: 書く設定。
//
// 戻り値:
//   - 書けなかったときのエラー。
func Save(path string, file File) error {
	// 場所が決められないときは、書けない。
	if path == "" {
		return errors.New("設定ファイルの場所を決められません(環境変数 LAUNCHS_CONFIG で指定してください)")
	}
	// フォルダを作ってから、本人だけが読める権限で書く。
	if mkdirError := os.MkdirAll(filepath.Dir(path), 0o700); mkdirError != nil {
		return fmt.Errorf("設定のフォルダを作れませんでした: %w", mkdirError)
	}
	data, encodeError := json.MarshalIndent(file, "", "  ")
	if encodeError != nil {
		return encodeError
	}
	if writeError := os.WriteFile(path, append(data, '\n'), 0o600); writeError != nil {
		return fmt.Errorf("設定ファイルを書けませんでした: %w", writeError)
	}
	// 既存のファイルの権限が緩いときのために、書いたあとにも、権限を合わせる。
	return os.Chmod(path, 0o600)
}

// Remove は、設定ファイルを消す(無ければ、何もしない)。
//
// 引数:
//   - path: 設定ファイルのパス。
//
// 戻り値:
//   - 消せなかったときのエラー。
func Remove(path string) error {
	// 場所が無いときは、何もしない。
	if path == "" {
		return nil
	}
	if removeError := os.Remove(path); removeError != nil && !errors.Is(removeError, os.ErrNotExist) {
		return removeError
	}
	return nil
}
