-- ウィザードの任意の設定(データベース、消えない保存先、起動設定、独自の名前)。dev-docs/endpoints/github.md
ALTER TABLE github_apps
    -- 起動するときに使う内容。起動を始めたら、空にする(環境変数の控えを、残さない)。
    ADD COLUMN options      jsonb NOT NULL DEFAULT '{}',
    -- 独自の名前(<名前>-run.<ベースドメイン>)。指定が無ければ空。
    ADD COLUMN subdomain    text  NOT NULL DEFAULT '',
    -- 独自の名前を設定できなかった理由。
    ADD COLUMN domain_error text  NOT NULL DEFAULT '';
