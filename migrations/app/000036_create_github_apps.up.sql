-- GitHub のリポジトリから作ったアプリ(dev-docs/endpoints/github.md)。ビルドを待って起動し、以降は push のたびに反映する。
CREATE TABLE github_apps (
    -- "ghapp-" + UUID v4。アプリ側で作る。
    id                 text        PRIMARY KEY,
    -- 持ち主と、作る先のプロジェクト。
    user_id            text        NOT NULL,
    project_id         text        NOT NULL,
    -- 対象のリポジトリ(「所有者/名前」と、GitHub の中の番号)と、公開先のイメージ名(タグを除く)。
    repository         text        NOT NULL,
    repository_id      bigint      NOT NULL,
    image_name         text        NOT NULL,
    -- ビルドの方法。
    method             text        NOT NULL,
    context            text        NOT NULL,
    dockerfile         text        NOT NULL DEFAULT '',
    -- 起動の内容。port が 0 なら、公開しない。
    spec               text        NOT NULL,
    port               integer     NOT NULL DEFAULT 0,
    auto_update        boolean     NOT NULL DEFAULT true,
    -- building: ビルド待ち / deploying: 起動中 / live: 公開済み / failed: 失敗(failed_stage が段階)。
    status             text        NOT NULL CHECK (status IN ('building', 'deploying', 'live', 'failed')),
    failed_stage       text        NOT NULL DEFAULT '',
    message            text        NOT NULL DEFAULT '',
    -- 直近のビルド。
    build_requested_at timestamptz NOT NULL,
    build_run_id       bigint      NOT NULL DEFAULT 0,
    build_status       text        NOT NULL DEFAULT '',
    build_url          text        NOT NULL DEFAULT '',
    build_steps        jsonb       NOT NULL DEFAULT '[]',
    -- 公開されたイメージを、取得できなかった回数。
    pull_attempts      integer     NOT NULL DEFAULT 0,
    -- 起動した部品と、反映済みのコミット。
    apply_id           text        NOT NULL DEFAULT '',
    deploy_id          text        NOT NULL DEFAULT '',
    ingress_id         text        NOT NULL DEFAULT '',
    deployed_commit    text        NOT NULL DEFAULT '',
    -- 次に見回る時刻。
    next_check_at      timestamptz NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now()
);
-- 同じ利用者は、同じリポジトリを 1 つだけ(workflow のファイルが 1 つのため)。
CREATE UNIQUE INDEX github_apps_user_repository_idx ON github_apps (user_id, repository_id);
-- プロジェクトの一覧と、見回りに使う。
CREATE INDEX github_apps_project_idx ON github_apps (user_id, project_id, created_at DESC);
CREATE INDEX github_apps_next_check_idx ON github_apps (next_check_at);
