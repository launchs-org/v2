-- ビルドするブランチを選べるようにする。dev-docs/endpoints/github.md
ALTER TABLE github_apps
    -- ビルドするブランチ。空は、この列より前に作ったもの(既定のブランチ)。
    ADD COLUMN branch text NOT NULL DEFAULT '';
