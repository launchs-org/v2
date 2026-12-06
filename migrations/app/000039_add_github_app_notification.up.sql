-- ビルドが終わったことを、workflow が OIDC の token を添えて知らせる。dev-docs/endpoints/github.md
ALTER TABLE github_apps
    -- workflow から最後に知らせが届いた時刻。無ければ NULL。
    ADD COLUMN notified_at timestamptz,
    -- 最後に見回りを始めた時刻。これより新しい知らせがあれば、すぐ見回る。
    ADD COLUMN checked_at  timestamptz;
