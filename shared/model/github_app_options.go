package model

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"launchs/shared/apperror"
)

const (
	// maxEnvCount は、環境変数の数の上限(deploy の起動設定と同じ)。
	maxEnvCount = 100
	// maxEnvNameLength と maxEnvValueLength は、環境変数の名前と値の長さの上限。
	maxEnvNameLength  = 128
	maxEnvValueLength = 4096
	// maxCommandLength は、起動コマンドの長さの上限。
	maxCommandLength = 1024
	// maxArgCount と maxArgLength は、起動引数の数と長さの上限。
	maxArgCount  = 100
	maxArgLength = 4096
)

// envNamePattern は、環境変数の名前の形。
var envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// githubDatabases は、一緒に作れるデータベース(テンプレートの ID)。
var githubDatabases = []string{"postgres", "mariadb", "redis"}

// GitHubAppOptions は、GitHub から作るアプリの、任意の設定。
type GitHubAppOptions struct {
	// Database は、一緒に作るデータベースのテンプレートの ID。空なら作らない。
	Database string `json:"database,omitempty"`
	// DatabaseStorageMB は、データベースのボリュームの大きさ。0 ならテンプレートの既定。
	DatabaseStorageMB int `json:"databaseStorageMB,omitempty"`
	// MountPath は、消えない保存先をマウントする場所。空なら作らない。
	MountPath string `json:"mountPath,omitempty"`
	// MountSizeMB は、保存先の大きさ。
	MountSizeMB int `json:"mountSizeMB,omitempty"`
	// Env は、環境変数。
	Env map[string]string `json:"env,omitempty"`
	// Command は、起動コマンド。空ならイメージの既定。
	Command string `json:"command,omitempty"`
	// Args は、起動引数。
	Args []string `json:"args,omitempty"`
}

// Validate は、任意の設定を確かめる。
//
// 引数:
//   - maxVolumeSizeMB: ボリューム 1 つの大きさの上限。
//
// 戻り値:
//   - 不正なら invalid_request(理由つき)。
func (options GitHubAppOptions) Validate(maxVolumeSizeMB int) error {
	// データベースは、決まった中から選ぶ(大きさの範囲は、テンプレートが確かめる)。
	if options.Database != "" && !slices.Contains(githubDatabases, options.Database) {
		return apperror.New(apperror.KindInvalidRequest, "指定できないデータベースです")
	}
	// 保存先は、場所と大きさを確かめる。
	if options.MountPath != "" {
		if mountError := ValidateMounts([]MountSpec{{VolumeID: VolumeIDPrefix + "storage", MountPath: options.MountPath}}); mountError != nil {
			return mountError
		}
		if options.MountSizeMB < 1 || options.MountSizeMB > maxVolumeSizeMB {
			return apperror.New(apperror.KindInvalidRequest, "保存先の大きさは、1〜"+strconv.Itoa(maxVolumeSizeMB)+" MB で指定してください")
		}
	}
	// 環境変数。
	if len(options.Env) > maxEnvCount {
		return apperror.New(apperror.KindInvalidRequest, "環境変数は 100 個までです")
	}
	for name, value := range options.Env {
		if !envNamePattern.MatchString(name) || len(name) > maxEnvNameLength || len(value) > maxEnvValueLength {
			return apperror.New(apperror.KindInvalidRequest, "環境変数の名前か値が、正しくありません: "+name)
		}
	}
	// 起動コマンドと引数。
	if len(options.Command) > maxCommandLength || strings.ContainsRune(options.Command, 0) {
		return apperror.New(apperror.KindInvalidRequest, "起動コマンドは 1024 文字までです")
	}
	if len(options.Args) > maxArgCount || slices.ContainsFunc(options.Args, func(argument string) bool { return len(argument) > maxArgLength }) {
		return apperror.New(apperror.KindInvalidRequest, "起動引数は、100 個まで、1 つ 4096 文字までです")
	}
	return nil
}
