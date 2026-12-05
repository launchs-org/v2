-- アカウントの GitHub の接続(1 アカウントに 1 つ)。設計は dev-docs/endpoints/github.md。
CREATE TABLE github_connections (
    -- 持ち主のユーザー ID。認証は別のデータベースなので、外部キーは張らない。
    user_id    text        PRIMARY KEY,
    -- つないだ GitHub のアカウント名(表示用)。
    login      text        NOT NULL DEFAULT '',
    -- 暗号化した access token(shared/credential)。
    credential bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
