-- GitHub から読んだ、リポジトリの一覧と中身の控え(dev-docs/endpoints/github.md)。
-- 画面の API は、ここを読むだけで、GitHub を呼ぶのは、見回り役(リーダー)だけにする。
CREATE TABLE github_caches (
    user_id      text        NOT NULL,
    -- 空なら一覧、「所有者/名前」ならそのリポジトリの中身。
    repository   text        NOT NULL DEFAULT '',
    -- 読んだ結果。まだ読めていなければ NULL。
    data         jsonb,
    -- 直近の読み取りの失敗の理由(成功なら空)。
    error        text        NOT NULL DEFAULT '',
    fetched_at   timestamptz,
    -- 取り直しを依頼した時刻。依頼が無ければ NULL。
    requested_at timestamptz,
    PRIMARY KEY (user_id, repository)
);
-- 見回り役が、依頼のあるものを探すために使う。
CREATE INDEX github_caches_requested_idx ON github_caches (requested_at) WHERE requested_at IS NOT NULL;
