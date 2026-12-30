# AIレビュー環境

開発チャットからの明示依頼で、読み取り専用の別セッションがPRを確認し、専用BotがGitHubにコメントする。

[初回レビューと再レビュー](#初回レビューと再レビュー) ｜ [オフライン検証](#オフライン検証) ｜ [動作確認](#動作確認) ｜ [中断と復旧](#中断と復旧)

コマンドはリポジトリのルートから実行する。

## 初回レビューと再レビュー

「PR #7 をレビューしてください」で投稿する。「PR #7 をプレビューしてください」ならチャットで確認できる。作成報告、push、返信だけでは起動しない。修正をpushするかGitHubのBotの行指摘に本人が返信したら「PR #7 の修正を再レビューしてください」「PR #7 の回答を確認してください」と依頼する。問題がなければ確認結果を報告して終了する。同じ版で本人の回答が増えず内容にも変更がなければ投稿済みIDを返す。

[共通手順](skills/pr-review/SKILL.md)に加え、`--skill` で指定した専門スキルだけを読み込む。指定を省略すると `--focus` の希望観点、次に変更ファイルと差分で選ぶ。例えばテストには qa、Goの実装には senior、並行処理には systems を追加し、該当がなければ senior を使う。選択結果は `--plan` の skills とレビュー本文に表示する。

| 指定 | 専門スキル |
|---|---|
| senior | [Senior Engineer](skills/senior/SKILL.md) |
| systems | [Systems Engineer](skills/systems/SKILL.md) |
| architect | [Architect](skills/architect/SKILL.md) |
| qa | [QA Engineer](skills/qa/SKILL.md) |
| tech-lead | [Tech Lead](skills/tech-lead/SKILL.md) |

「PR #7 をアーキテクトとQAの観点でレビューしてください」に対応するコマンドは `python3 .ai-review/scripts/review.py review 7 --skill architect --skill qa --publish`。

例の7を実際の番号に置き換える。最初のコマンドは送信前の確認、2番目は推論してプレビュー、3番目は同じ版の保存済み結果を投稿する。初回から直接投稿する場合は3番目だけでよい。最後は修正後の再依頼。

```sh
python3 .ai-review/scripts/review.py review 7 --plan
python3 .ai-review/scripts/review.py review 7
python3 .ai-review/scripts/review.py review 7 --publish
python3 .ai-review/scripts/review.py review 7 --again --publish
```

- 設計意図は `--intent '仕様を守りつつ時刻を固定したい'`、希望観点は `--focus '期限切れと未登録キーの境界'` で指定できる。プレビューと投稿に同じ引数を使う。
- `--doc docs/仕様/コマンド仕様.md` で関連仕様やテストを選べる。複数ある場合は繰り返す。資料には手元のGitに存在するbase SHAの通常ファイルを使う。取得できない場合はベースブランチをfetchしてから再実行する。
- 対象外の変更を含むPRでは `--plan` の `files` と `excluded` を確認し、同じ引数に `--expect <sha256>` を付ける。PR本文や資料が変われば停止する。対象外の内容とファイル名は推論に渡さない。
- 入力はPRの題名・本文、指定した意図と観点、Goの差分、許可したMarkdownやGoモジュールファイル、指定資料、再レビュー時の前回の本文、専用Botの行指摘・会話欄の個別指摘とそれぞれに対する本人・Botの返信。承認済みの資料に機密情報が含まれないことを確認する。機械検出は代表的な認証情報の形式に限る。
- 投稿は初回、修正版、同じ版での新しい本人の回答確認ごとに1件の COMMENT レビュー。本文は総評1件。個別の指摘・質問は1件ずつ、照合できた追加行は Files changed に、全体への問いや引用不一致の項目は Conversation に投稿する。行コメントには元スレッドで返信する。会話欄では元のBotコメントのリンク（https://github.com/owner/repo/pull/7#issuecomment-123 の形式）を回答に含めると、再レビューでその指摘と関連付ける。Botも同じリンクを付けて会話欄に返信する。承認やスレッド解決は本人が行う。

## 配置とバージョン管理

Mini-Redis直下の `.ai-review/` に置き、Mini-Redis本体のGitリポジトリで管理する。認証設定・秘密鍵・履歴などのローカルデータは `.gitignore` で除外する。

[レビュー仕様](docs/レビュー仕様.md) ｜ [運用と検証の記録](docs/運用と検証の記録.md)

| 場所 | 用途 |
|---|---|
| [scripts/](scripts/) | `review.py` でレビュー、`setup_bot.py` でBot設定、`stage2.py` で確認用PRを準備 |
| [pr_review/](pr_review/) | CLI、入力取得、スキル選択、推論、投稿、台帳 |
| [skills/](skills/) | 共通手順と5つの専門スキル |
| [tests/](tests/) | オフライン検証 |
| [docs/](docs/)・[archive/](docs/archive/) | 現行仕様・運用記録と依頼・移行の経緯 |

## オフライン検証

Python 3.12以上と `PyJWT[crypto]` を使う。依存が不足していれば仮想環境で `python3 -m pip install -r .ai-review/requirements.txt` を実行する。

```sh
python3 -m unittest discover -s .ai-review/tests -v
python3 .ai-review/scripts/review.py --help
```

## WSLからまとめて初期設定する

GitHubに接続できるWSLでリポジトリのルートから実行する。本人アカウントは初期設定でテスト用PRを作るために使い、レビュー投稿には専用Botを使う。

```sh
gh auth login --hostname github.com --web --git-protocol ssh --skip-ssh-key
python3 .ai-review/scripts/setup_bot.py
```

1. 表示されたループバックURLを同じPCのブラウザで開き、本人のアカウントで専用Appの登録を承認する。登録画面の待ち時間は10分。WSLのlocalhost転送が必要。
2. 端末に表示されたGitHubのインストールURLで対象リポジトリだけを選ぶ。秘密鍵はWSLの `~/.config/mini-redis-review/app.pem` に自動保存される。
3. `PR` と入力すると、GitHub上のmainから `ai-review/stage-0` を作り、テスト文書1件だけのPRを開く。ローカルの作業差分は含めない。設定とPR番号を保存した後、プレビューまで実行する。

設定済みのAppは再実行時に再利用する。個人名義でのPR作成権限、Appの登録・導入権限が必要。App登録後にインストールを中断した場合はGitHubのApp画面から導入し直す。

## GitHubで手動設定する場合

1. WSLで [GitHub CLI](https://cli.github.com/) を導入し、`gh --version` で確認する。CLIには実行ごとに専用の認証情報を渡す。
2. GitHubの Settings → Developer settings → GitHub Apps から専用Appを作成する。Webhookを無効にし、リポジトリ権限で Pull requests の Read and write、Contents の Read-only を選ぶ。Install App で対象リポジトリのみに導入する。
3. Appの設定画面で秘密鍵を生成し、WSLのリポジトリ外の `~/.config/mini-redis-review/app.pem` に保存する。`chmod 600 ~/.config/mini-redis-review/app.pem` を実行する。チャットや設定ファイルに秘密鍵の本文を貼らない。
4. 本人がテスト用ブランチで1行以上追加した通常PRを作る。下書きは除く。
5. [設定例](config.example.toml) を同じ場所の `config.toml` にコピーする。リポジトリ名、PR作成者の数値ID（`author_id`）、テスト用PR番号（`test_pr`）、App ID、Appのスラッグに `[bot]` を付けたログイン名、秘密鍵のパスを設定する。本人の数値IDは公開プロフィールの `https://api.github.com/users/ユーザー名` の `id` で確認できる。

## 動作確認

普段使うWSLでChatGPTにログインしたCodex CLIを使う。`--doctor` は推論を行わず、認証方式と必要なオプションを確認する。`--smoke` は架空の差分で推論を1回実行する。成功時に確認範囲、指摘数、利用量を表示する。両方ともGitHubの認証は不要。

```sh
python3 .ai-review/scripts/review.py --doctor
python3 .ai-review/scripts/review.py --smoke
```

過去の変更を使う場合は次のコマンドで送信対象を確認する。`--plan` を外すと題材ごとに1回推論し、結果を端末に表示する。評価コマンドでGitHubへの投稿はできない。

```sh
python3 .ai-review/scripts/review.py review --sample expire --plan
python3 .ai-review/scripts/review.py review --sample parens --plan
```

WSLでは最初にログインと一時ディレクトリの作成権限を確認する。内部DBの初期化エラー時は `codex login status` と `python3 .ai-review/scripts/review.py --doctor` の結果を照合し、Codexのデータ保存先が自分のアカウントから利用できるか確認する。認証ファイルをチャットに貼る必要はない。

初回の結合試験には、本人の同一リポジトリ内の通常PRで、テキストのGo差分があるものを使う。段階0のテスト文書だけを追加したPRは入力対象外になる。最初はプレビューで入力と指摘を照合し、専用Botの投稿後、行位置とスレッドを確認する。該当行に本人が回答し、修正をpushした後で再レビューを依頼する。初回投稿、修正push、再依頼の3時点で件数を比べる。

### 段階2の専用PRを使う場合

段階0の模擬投稿用PRは投稿確認用の文書だけを含む。段階2用には次の手順で別のPRを用意できる。既に試験に使える通常PRがある場合は直接その番号を指定する。

~~~sh
python3 .ai-review/scripts/stage2.py
python3 .ai-review/scripts/stage2.py --create
~~~

1. 引数なしのコマンドは、設定したリポジトリ、専用ブランチ、送信予定のGoテストをローカルで表示する。
2. `--create` を実行すると、本人のGitHub CLIでGitHub上のmainを起点に `ai-review/stage-2` と通常PRを作成する。変更は `internal/reviewfixture/window_test.go` だけ。ブランチ切り替え、手元の作業ツリーの読み取り、ローカルのコミットのpushは行わない。段階0の設定・PRは引き続き利用できる。初回準備時に推論やレビュー投稿は発生しない。
3. 専用Botで `--plan` が自動実行される。URLと `number`、`files` の1件を確認してから、[初回レビュー](#初回レビューと再レビュー)でその番号を指定する。確認に失敗した場合は原因を解消し、同じコマンドを再実行して既存PRを再利用する。
4. 行指摘を確認し、本人がGitHubの該当スレッドに判断理由を返す。次のコマンドでテスト用の修正を反映して再度入力一覧を確認する。修正後は `review <番号> --again --publish` で再依頼する。修正pushだけで投稿が増えないこと、同じ指摘が再掲されないことを確認する。

~~~sh
python3 .ai-review/scripts/stage2.py --fix
~~~

既存のブランチやPRの版、作成者、ファイル内容が想定外の場合は停止する。試験終了後はマージせずにGitHubでPRを閉じる。

### 対象ファイルが0件の場合

番号を省略すると、現在のブランチに合致する本人のPRを優先し、合致しなくても候補が1件ならそのPRを選ぶ。作業ツリーの未コミット差分や、PRのブランチにpushしていない変更は含まれない。

~~~sh
python3 .ai-review/scripts/review.py review --plan
~~~

出力の `number` がPR番号、`files` が対象、`excluded` が除外したパス。全件除外なら `calls` は0、`sha256` はnullとなる。`--expect` を付けても対象外の資料は送信されない。段階0のテスト文書だけのPRが選ばれたら、[操作例](#初回レビューと再レビュー)でGoの差分を含む本人のPR番号を明示する。

## チャットの実行権限

同じWSLでも、チャットの実行環境でネットワーク通信やCodexの保存先が制限される場合がある。通常のWSLで成功し、チャット側で `CODEX_SANDBOX_NETWORK_DISABLED=1` が設定されている場合、[起動ルール](../AGENTS.md) に従って、対象のコマンドに限って実行権限を申請する。チャットの権限設定によっては依頼のたびに承認が必要になる。

- `--plan` は専用BotでPRを読み、資料の一覧とハッシュを確認する。推論・投稿は0回。`calls` はレビューを実行する場合の予定回数を表す。
- 同じPRと引数に `--expect` と確認したハッシュを付けると、入力の変更を検出した時点で停止する。プレビューだけなら `--publish` を付けない。確認済みの版と入力、スキルの定義が同じ場合は保存済みの結果を使う。
- 外部通信を許可する対象はレビューを管理するPythonプロセス。Codexの読み取り専用設定や、投稿を専用Bot名義に限定する条件は引き続き適用する。認証エラーや権限申請の却下時は停止する。

## 学習履歴と技術的な選択肢

履歴の検索・記録はローカルで行い、推論やGitHub通信は発生しない。検索は入力した文字列を含む記録を表示する。

```sh
python3 .ai-review/scripts/review.py history search '期限'
python3 .ai-review/scripts/review.py history add --topic '期限' --target 'store' --condition '未登録キー' --decision '操作後の状態も確認する' --status '未解消'
python3 .ai-review/scripts/review.py history compare 1 --current '期限切れキー'
python3 .ai-review/scripts/review.py history delete 1
```

`add` の出力にあるIDを `compare`・`delete` に指定する。`compare` は以前と今回の条件を並べ、違いの解釈は本人が行う。`delete` が削除するのは指定IDの本人の記録のみ。投稿済みの行指摘・会話欄の個別指摘と、再レビュー時に取得して投稿済みとなった本人・Botのスレッド返信も検索できる。再レビュー前の新しい返信や総評は自動取得・検索されない。解消状態を推測できない履歴は「不明」と表示する。同じ論点が投稿と取得履歴の両方に現れる場合がある。

提案対象は、指定した課題に適したテスト手法と言語構文。代替設計や他のOSS・外部ライブラリ等の紹介は対象外とする。本人が必要なときだけ依頼し、範囲外や情報不足の場合は提案なしで理由を返す。引数に指定した内容はCodexに送信され、1回の推論で利用枠を消費する。履歴は自動送信されない。前回との違いを比較したいときは、送信してよい必要な条件だけ `--context` に明示する。AIの出力は分類の形式を確認するが、内容が必ず範囲内であることを機械的に保証するものではない。

```sh
python3 .ai-review/scripts/review.py options '期限のテスト方法' --context '固定時刻を使い、境界条件を検証したい'
```

履歴・投稿台帳の保存先は `.ai-review/data/state.sqlite3`。処理の停止中、SQLiteのバックアップ機能でバックアップを作れる。次の例はまだ存在しないバックアップ先を使う。機密情報を含み得るため安全に保管する。

```sh
sqlite3 .ai-review/data/state.sqlite3 '.backup .ai-review/data/state-backup.sqlite3'
```

復旧時は全処理を停止し、現在の台帳も別に保全したうえでバックアップを復元する。古いバックアップでは復元後に行われた投稿・記録が欠けるため、GitHub上の投稿と照合する。本人の記録の削除は上記の `history delete` を使う。削除はデータベース上の削除であり、ディスク上の完全消去は保証しない。台帳全体を削除・初期化するとレビューの重複防止や投稿の復旧情報も失うため、履歴だけを消す方法として使わない。

## 模擬投稿テスト（段階0）

段階0では本人が「PR #7 に模擬指摘を投稿してください」と明示したときにテスト投稿する。以下の7は実際のテスト用PR番号に置き換える。

```sh
python3 .ai-review/scripts/review.py
python3 .ai-review/scripts/review.py 7
python3 .ai-review/scripts/review.py 7 --publish-test
python3 .ai-review/scripts/review.py --pending
```

プレビューでもGitHub Appの認証と対象の読み取りを行う。GitHub上でBot名義、追加行の位置、通知、同じ依頼を繰り返した際の投稿件数を確認する。

## 中断と復旧

`python3 .ai-review/scripts/review.py --pending` で未完了の推論・投稿を確認する。レビュー入力のハッシュ、スキルの版、スレッド履歴、使用量、結果を台帳に記録する。

- 推論失敗時は利用枠と原因を確認したうえで、同じ依頼に `--retry` を付けた場合だけ再推論する。投稿前に資料を変えてプレビューを作り直す場合も同様。プロセスが異常終了し running のまま残ったときは他の起動が終了したことを確認する。
- 投稿時に中断した場合は元と同じ番号、入力オプション、`--publish` で照合する。本文、会話欄の各指摘、各返信は別に照合し、保存した結果を再利用する。保留中の台帳を消さない。
- スキル移行前に投稿を開始した結果は旧版のまま復旧する。未投稿の旧プレビューは、内容と使用量を確認後、`--retry` を明示して選択したスキルで生成し直す。旧方式の行指摘も再レビュー対象に含める。
- 各依頼は単発で、推論は最大1回、入力資料は96,000バイト、実行は180秒まで。CLIから利用量を確認できない場合も投稿を停止する。ChatGPT認証専用で、毎回のクレジット残高確認は省略する。


Ctrl+Cで停止する。処理の状態と投稿予定の本文はローカルの `data/state.sqlite3` に残る。`--pending` はGitHubに接続せず未完了分を表示する。

- `rejected` は対象更新や権限エラーなど。原因を解消して再依頼する。利用制限時は解除まで待つ。
- `pending` は投稿中または成否不明。同じ依頼を再度実行するとGitHubの既投稿と照合する。照合できない場合は重複を避けて保留する。GitHub上の状態を確認するまで台帳を保持する。
- 投稿後に新しいコミットが入ると別の版として扱う。追加のpushだけでは起動しない。

認証用の秘密鍵は署名にだけ使い、トークンは一時的に `gh` の環境に渡す。App IDとBot名、対象リポジトリを照合する。専用リポジトリでコード・テスト・仕様書を管理する。実際の設定 `config.toml`、投稿台帳 `data/state.sqlite3`、実行履歴はGit管理外で、復旧時に必要なため本人がローカルで保管する。

認証方式の参照先は [GitHub Appのインストールトークン](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app) と [gh api](https://cli.github.com/manual/gh_api)。
