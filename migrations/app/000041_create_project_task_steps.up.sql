-- タスクの手順(Activity)の、試行ごとの記録。worker の interceptor が、Activity の開始と終了のときに書く。
-- 画面の「タスク」で、手順ごとの時間、入力と結果の要約、やり直しの履歴を見るために使う。
-- タスク(project_tasks)とは、Workflow の ID と実行の ID で結びつける(タスクが先に保存される保証は無いので、外部キーは張らない)。
CREATE TABLE project_task_steps (
    id             bigserial   PRIMARY KEY,
    workflow_id    text        NOT NULL,
    run_id         text        NOT NULL,
    -- Temporal の Activity の ID(同じ Workflow の中で、Activity の実行ごとに一意)。
    activity_id    text        NOT NULL,
    -- Activity の名前(shared/workflow の ...ActivityName)。
    activity_type  text        NOT NULL,
    -- 何回目の試行か(1 から。2 以上はやり直し)。
    attempt        integer     NOT NULL,
    -- running、succeeded、failed のどれか。
    status         text        NOT NULL,
    -- 入力と結果の要約(秘密を含みうる項目は、出していない)。
    input_summary  text        NOT NULL DEFAULT '',
    result_summary text        NOT NULL DEFAULT '',
    -- 失敗の理由(整えたもの)。成功なら空。
    error          text        NOT NULL DEFAULT '',
    started_at     timestamptz NOT NULL,
    finished_at    timestamptz,
    UNIQUE (workflow_id, run_id, activity_id, attempt)
);
-- タスクから、手順を引く(開始の昇順)。
CREATE INDEX project_task_steps_task_idx ON project_task_steps (workflow_id, run_id, started_at, id);
