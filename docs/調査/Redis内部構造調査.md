# Redis 内部構造・機能・設計思想の調査

調査日: 2026-12-06。対象は Redis Open Source の公式ドキュメント（`latest`）と公式リポジトリの `unstable` ブランチ。`unstable` は更新されるため、本書のソース構成は固定リリースの保証ではない。Mini-Redis 側は、この日に閲覧できた `docs/` と `internal/` の状態を記録する。以下の「Redis の事実」と「Mini-Redis の設計候補」は別物であり、本書は要件定義ではない。

## 1. Redis の位置づけと処理の全体像（Redis の事実）

Redis は、メモリを主たる保存場所とするデータ構造サーバーである。文字列だけの KVS にとどまらず、リスト・ハッシュ・集合・ソート済み集合・ストリーム等をキーに結び付け、型ごとのコマンドで操作する。キャッシュ、データベース、メッセージング等に使われる。永続化や分散配置も選択できるが、全機能が常に有効なわけではない。[データ型](https://redis.io/docs/latest/develop/data-types/)・[公式リポジトリ](https://github.com/redis/redis)

```text
クライアント ─ TCP/Unix ソケット ─ 接続・入出力バッファ
                                  ↓
                         イベントループ / RESP 解析
                                  ↓
                         コマンド検索・検証・実行
                                  ↓
                         キースペース / 型別オブジェクト
                                  ↕
              期限・メモリ管理 / 永続化 / レプリケーション
```

これは責務を示す概念図であり、ソースの厳密なモジュール境界ではない。

### 接続、イベントループ、プロトコル

- 接続管理は受け付け、クライアントごとの入力・出力バッファ、認証や選択 DB などの状態、切断を扱う。複数の接続を I/O 多重化で監視し、Linux では `epoll` 用の実装がある（`networking.c`、`ae.c`、`ae_epoll.c`）。[ソース](https://github.com/redis/redis/tree/unstable/src)
- 通常のコマンドは主としてメインスレッドで直列に実行される。これは接続が一つしか扱えないという意味ではない。長いコマンドは他の要求の待ち時間を増やす。一方、I/O スレッド、バックグラウンド I/O のスレッド、RDB 保存や AOF 書き換え時の子プロセスなどがあり、「Redis 全体が単一スレッド」は不正確。並列処理の範囲はバージョンと設定で変わる。[レイテンシの説明](https://redis.io/docs/latest/operate/oss_and_stack/management/optimization/latency/)・[ソース](https://github.com/redis/redis/tree/unstable/src)
- RESP はクライアントとサーバーの通信形式。要求はコマンド名と引数の文字列配列で表し、応答には文字列、整数、配列、エラー等の型がある。長さを明示する bulk string はバイナリ安全。RESP2 と RESP3 には差がある。[RESP 仕様](https://redis.io/docs/latest/develop/reference/protocol-spec/)

### コマンド、キースペース、内部表現

コマンド処理は名前の検索、引数・権限・対象キー等の確認、型別処理の呼び出し、応答や変更の伝播につながる。コマンドは単なる `switch` 以上のメタデータを持つ。キースペースはキーからオブジェクトを引く領域で、有効期限情報も関連付けられる。[コマンド一覧](https://redis.io/docs/latest/commands/)・[ソース](https://github.com/redis/redis/tree/unstable/src)

公開データ型と内部エンコーディングは同一ではない。以下は代表例で、要素数・要素サイズ・バージョンにより変化する。特定型に常に一つの実装が対応するという意味ではない。[データ型](https://redis.io/docs/latest/develop/data-types/)・[メモリ最適化](https://redis.io/docs/latest/operate/oss_and_stack/management/optimization/memory-optimization/)・[ソース](https://github.com/redis/redis/tree/unstable/src)

| 公開される型・用途 | 代表的な内部表現 |
| --- | --- |
| String | SDS を使う文字列表現、整数エンコーディング等 |
| List | quicklist と、そのノードで使われる listpack 等 |
| Hash | 小規模時の listpack、規模拡大時のハッシュテーブル（dict）等 |
| Set | 整数のみの小集合向け intset、listpack、dict 等 |
| Sorted Set | 小規模時の listpack、skiplist と dict の組合せ等 |
| Stream | radix tree と listpack 等 |
| キースペース全体 | ハッシュテーブル系の索引。`kvstore.c` も参照 |

### 期限・容量・永続化

- TTL はキーごとの期限。アクセス時に期限切れを見つける受動削除と、周期的に期限付きキーを調べる能動削除を組み合わせる。期限切れの未アクセスキーを残し続けないために能動削除が必要。ただし削除の時刻が厳密に期限時刻と一致するとは限らない。[Redis の期限説明](https://redis.io/docs/latest/operate/oss_and_stack/management/optimization/latency/)・[ソース](https://github.com/redis/redis/blob/unstable/src/expire.c)
- `maxmemory` はメモリ使用量の上限設定。上限に達した際の eviction は、`noeviction`、LRU/LFU の近似、ランダム、残り TTL を利用するポリシー等から選ぶ。eviction は容量制約、expiration は時刻による期限という別の契機。[eviction](https://redis.io/docs/latest/develop/reference/eviction/)・[ソース](https://github.com/redis/redis/blob/unstable/src/evict.c)
- RDB は時点のスナップショット、AOF は書き込み操作を記録して再生する方式。両方の併用や永続化なしも可能。耐久性と負荷は保存・同期設定で変わる。[永続化](https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/)

### トランザクション・分散処理

- `MULTI` はコマンドをキューに入れ、`EXEC` が順に実行する。`WATCH` は監視キーの変更を検出して `EXEC` を中止できる。実行途中のコマンドエラーが起きても、先に成功したコマンドをロールバックしない。キュー投入段階のエラーによる `EXEC` 全体の中止とは区別する。[トランザクション](https://redis.io/docs/latest/develop/using-commands/transactions/)
- レプリケーションは既定で非同期。プライマリの変更をレプリカへ送り、切断後の部分再同期や全量同期も扱う。確認済み書き込みでも障害条件によって失われ得る。[レプリケーション](https://redis.io/docs/latest/operate/oss_and_stack/management/replication/)
- Sentinel は非 Cluster 構成の監視・障害検出・フェイルオーバーを担う。Cluster はキースペースを **16,384 ハッシュスロット**へ分割してノードに配置し、レプリカとフェイルオーバーも扱う。Sentinel、Cluster、単純なレプリケーションは役割を混同しない。[Sentinel](https://redis.io/docs/latest/operate/oss_and_stack/management/sentinel/)・[Cluster 仕様](https://redis.io/docs/latest/operate/oss_and_stack/reference/cluster-spec/)

## 2. 機能の分類（Redis の事実）

全コマンドの列挙ではなく、要件検討で領域を見落とさないための分類。製品・版により利用可能な機能が異なる。[コマンド一覧](https://redis.io/docs/latest/commands/)・[データ型](https://redis.io/docs/latest/develop/data-types/)

| 領域 | 代表例 |
| --- | --- |
| 接続・サーバー管理 | `PING`、`CLIENT`、`CONFIG`、`SELECT` |
| キー・String・期限 | `GET`、`SET`、`DEL`、`SCAN`、`EXPIRE`、`TTL` |
| 基本コレクション | List、Hash、Set、Sorted Set、Stream |
| 特化した表現 | Bitmap、HyperLogLog、Geospatial |
| メモリ・永続化 | `maxmemory`、eviction、RDB、AOF |
| トランザクション | `MULTI`、`EXEC`、`DISCARD`、`WATCH` |
| 分散・高可用性 | 非同期 replication、Sentinel、Cluster |
| メッセージング | Pub/Sub（`PUBLISH`、`SUBSCRIBE`） |
| プログラム可能性 | Lua スクリプト（`EVAL` 等）、Functions（`FCALL` 等）、Modules API |
| セキュリティ | ACL、認証、TLS |
| 観測 | `INFO`、`MONITOR`、`SLOWLOG`、レイテンシ監視 |
| 追加・高度な型 | JSON、Time Series、Vector Set、Search 等。コア型、モジュール、製品機能の区別と対応版は採用時に確認する |

## 3. 設計思想（Redis Manifesto と実装からの読み取り）

[Redis Manifesto](https://github.com/redis/redis/blob/unstable/MANIFESTO) は現在もリポジトリにある**歴史的な文書**。たとえば「将来 I/O の並列化を検討する」という記述は執筆時点の展望で、現在の I/O スレッド実装の不存在を意味しない。以下は Manifesto の趣旨の要約であり、現行 Redis の全判断を規定する仕様ではない。

| Manifesto の論点 | 趣旨 |
| --- | --- |
| Abstract Data Types / Fundamental API | データ構造に沿った操作と、その時間・空間計算量を API の中心に置く |
| Memory storage is #1 | メモリ中心のデータセットと予測しやすい操作を重視する |
| Code efficiency / Against complexity | CPU・メモリ効率を重んじ、価値に見合わない複雑さを増やさない |
| Threading is not a silver bullet | 主たるコアを概ね直列に保つ考え方と、複数インスタンスへの分割を論じる |
| Two levels of API | 分散しやすい操作と複数キー操作の制約を明示する |
| Code quality / Joy / Opportunistic programming | 理解・変更しやすいコード、開発の楽しさ、少ない複雑性で大きな価値を得る姿勢 |

「予測可能な性能」「shared nothing」はそれぞれ Manifesto のメモリ・効率・スレッド論の読み取りとして扱い、独立した標語や現行実装の絶対条件とはしない。

## 4. ソースを読む入口

以下のファイル名は 2026-12-06 に [公式 `unstable/src`](https://github.com/redis/redis/tree/unstable/src) の各ファイル URL が開けることを確認した。**特定リリースのタグやコミットまでは固定していない**。責務は調査のための概略であり、機能の全実装がその一ファイルに収まるという意味ではない。

| 観点 | 主なファイル |
| --- | --- |
| サーバー状態・コマンド | `server.c`、`server.h`、`networking.c` |
| イベントと Linux I/O 多重化 | `ae.c`、`ae_epoll.c` |
| キー・オブジェクト・基礎構造 | `db.c`、`object.c`、`dict.c`、`kvstore.c`、`sds.c` |
| 期限・容量 | `expire.c`、`evict.c` |
| 型別コマンド | `t_string.c`、`t_list.c`、`t_hash.c`、`t_set.c`、`t_zset.c`、`t_stream.c` |
| 保存とバックグラウンド I/O | `rdb.c`、`aof.c`、`bio.c` |
| トランザクション・分散 | `multi.c`、`replication.c`、`cluster.c`、`sentinel.c` |
| 認可・配信・拡張 | `acl.c`、`pubsub.c`、`module.c` |

## 5. 現行 Mini-Redis との対応（閲覧できた範囲の事実）

`docs/仕様/仕様書.md` 等は**仕様・予定**、`internal/` は**確認したコード**として区別した。仕様に記載されていても実装済みとはみなさない。現行コードにはサーバー起動用の `cmd/mini-redis` は見当たらない。

| Redis の領域 | Mini-Redis で確認したもの | 差・未確認点 |
| --- | --- | --- |
| 接続・実行モデル | `internal/server/connection.go` は接続から順に RESP を読み、コマンドを呼ぶ。[実行モデル設計書](../アーキテクチャ/実行モデル設計書.md)では接続ごとの並行通信を採用 | 接続受付・起動処理はこの閲覧範囲にない。Redis 型のイベントループやコマンド全体の直列実行は確認できない |
| RESP | `internal/resp/reader.go`、`writer.go` に RESP2 の一部。`docs/仕様/通信仕様.md` は要求を bulk string 配列に限定 | RESP3 や RESP2 全形式は対象外。読取エラー時の接続への返答は別途検証が必要 |
| コマンド | `internal/server/command.go` の `switch` に `PING`、`SET`、`GET`、`DEL`、`EXPIRE`、`TTL` | Redis のコマンド表・権限・キー仕様のようなメタデータは未実装。仕様のサイズ制限と実装の一致は未確認 |
| キースペース・型 | `internal/store/store.go` は `map[string]string` と期限用 `map[string]time.Time` を保持 | String 相当のみ。Redis のオブジェクト型や内部エンコーディングは未実装 |
| TTL | 同ファイルでアクセス時の期限判定・削除、`Set` 時の期限解除を確認 | 能動削除・周期処理は確認できない |
| 並行制御 | 同ファイルの `sync.Mutex` でストア操作を同期 | Redis と同じコマンド実行モデルではない。ネットワーク I/O 中はストアのロックを保持しない構造 |
| 永続化・伝播・分散等 | `docs/仕様/仕様書.md` では初期対象外 | 対応コードは `internal/` で確認できない。将来の設計候補 |

## 6. Mini-Redis への示唆（設計候補。要件の決定ではない）

確定しているのは[プロジェクトの目的](../仕様/プロジェクトの目的.md)にある、**小さく始め、Redis の機能・内部構造に段階的に近づける**方針である。以下は調査から生じた選択肢であり、実装順や採否を決めたものではない。

- 実行モデルは現行の接続ごとの処理と Mutex を出発点に、イベントループ・コマンド直列化を導入する目的とコストを比較する。
- データ型追加時は、公開する値の型と、その内部表現を分離して考える。ただし初期段階から SDS、listpack 等を Go に模倣する必要はない。
- コマンドが増えた段階で、引数、キー、読み書き、権限等のメタデータを一元管理する価値を検討する。
- TTL の能動削除、変更伝播、永続化は、何を契機に実行し、失敗時にどう扱うかを個別に比較する。
- Sentinel や Cluster などは現在の単一ノードの完成条件に追加しない。到達目標として調査を続ける。

## 7. 次の要件定義で決める論点

これは質問リストであり、今回の決定ではない。

| 論点 | 決めること |
| --- | --- |
| 実行モデル | 複数接続とコマンドの順序・原子性をどこまで保証し、現在の方式をいつ見直すか |
| データモデル | 初期の String とバイト列の範囲、将来型の公開仕様と内部表現の境界 |
| コマンド管理 | 必要なコマンド、引数検証、キー抽出、エラー形式、互換性の範囲 |
| クライアント状態 | 接続ごとに保持する状態、認証・DB 選択・トランザクションの導入時期 |
| TTL | 期限時刻の意味、受動削除に加える能動削除の必要性と予算 |
| 変更伝播 | 書き込みを将来の AOF・レプリケーションへどう渡し、順序と失敗をどう扱うか |
| 周期処理 | 期限掃除、計測、永続化等をどの契機・頻度・時間予算で実行するか |

## 参考資料

- [Redis 公式リポジトリ](https://github.com/redis/redis) / [Manifesto](https://github.com/redis/redis/blob/unstable/MANIFESTO) / [ソース一覧](https://github.com/redis/redis/tree/unstable/src)
- [コマンドリファレンス](https://redis.io/docs/latest/commands/) / [RESP 仕様](https://redis.io/docs/latest/develop/reference/protocol-spec/) / [データ型](https://redis.io/docs/latest/develop/data-types/)
- [永続化](https://redis.io/docs/latest/operate/oss_and_stack/management/persistence/) / [レプリケーション](https://redis.io/docs/latest/operate/oss_and_stack/management/replication/) / [Cluster 仕様](https://redis.io/docs/latest/operate/oss_and_stack/reference/cluster-spec/)
- [Sentinel](https://redis.io/docs/latest/operate/oss_and_stack/management/sentinel/) / [トランザクション](https://redis.io/docs/latest/develop/using-commands/transactions/) / [eviction](https://redis.io/docs/latest/develop/reference/eviction/) / [メモリ最適化](https://redis.io/docs/latest/operate/oss_and_stack/management/optimization/memory-optimization/)
