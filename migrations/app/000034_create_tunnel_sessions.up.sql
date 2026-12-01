-- 手元の CLI やツールから、deploy の Pod につないだ記録(tunnel コンテナ)。設計は dev-docs/cli.md。
-- 「誰が、いつ、どこにつないだか」を残す。つないだ先で流れた中身(入力、出力)は、残さない。
CREATE TABLE tunnel_sessions (
    -- セッションの ID("tunnel-" + UUID v4)。
    id           text        PRIMARY KEY,
    -- つないだユーザー。認証は別のデータベースなので、外部キーは張らない。
    user_id      text        NOT NULL,
    -- つないだ先の deploy と、そのプロジェクト。
    project_id   text        NOT NULL,
    deploy_id    text        NOT NULL,
    -- つないだ Pod の名前。
    pod_name     text        NOT NULL DEFAULT '',
    -- 種類。いまは forward(ポートの転送)だけ。exec は、あとから足す。
    kind         text        NOT NULL CHECK (kind IN ('forward', 'exec')),
    -- 詳細。forward は、ポートの番号。
    detail       text        NOT NULL DEFAULT '',
    -- API トークンでつないだときの、その ID(ログインの access token なら、空)。
    token_id     text        NOT NULL DEFAULT '',
    -- 接続元の IP アドレス。
    client_ip    text        NOT NULL DEFAULT '',
    -- 受け付けたコンテナ(tunnel の Pod の名前)。落ちたときに、終わっていない行を調べる手がかり。
    instance     text        NOT NULL DEFAULT '',
    started_at   timestamptz NOT NULL DEFAULT now(),
    -- 終わった日時。つながっている間は NULL。
    ended_at     timestamptz,
    -- 流れた量(バイト)。bytes_in は、手元から Pod へ。bytes_out は、Pod から手元へ。
    bytes_in     bigint      NOT NULL DEFAULT 0,
    bytes_out    bigint      NOT NULL DEFAULT 0,
    -- 終わった理由(client、server_error、max_duration、server_shutdown、pod_unreachable など)。
    close_reason text        NOT NULL DEFAULT ''
);

-- 利用者ごと・deploy ごとに、新しい順で見る。
CREATE INDEX tunnel_sessions_user_started_idx ON tunnel_sessions (user_id, started_at DESC);
CREATE INDEX tunnel_sessions_deploy_started_idx ON tunnel_sessions (deploy_id, started_at DESC);
