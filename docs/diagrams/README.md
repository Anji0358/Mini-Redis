# Mini-Redis 設計図

仕様書に記載された v0.1 の構成と、作業ツリーにある実装を照合した。各図の `.drawio` は diagrams.net で編集できる。PNG は同じ図の閲覧用。

| 図 | 編集用 | 閲覧用 | 確認箇所 |
| --- | --- | --- | --- |
| システム構成 | [drawio](01-system.drawio) | [PNG](01-system.png) | [仕様概要](../SPEC.md)、[Linux 運用](../operations.md)、[ロードマップ](../roadmap.md) |
| コンポーネント | [drawio](02-components.drawio) | [PNG](02-components.png) | [パッケージ設計](../architecture.md)、[server](../../internal/server)、[resp](../../internal/resp)、[store](../../internal/store) |
| コマンド処理のシーケンス | [drawio](03-command-sequence.drawio) | [PNG](03-command-sequence.png) | [通信仕様](../protocol.md)、[コマンド仕様](../commands.md)、[コマンド処理](../../internal/server/command.go#L16) |
| 並行処理・排他制御 | [drawio](04-concurrency.drawio) | [PNG](04-concurrency.png) | [並行処理](../architecture.md#並行処理と有効期限)、[Store 操作](../../internal/store/store.go#L29) |
| TTL の状態遷移 | [drawio](05-ttl-states.drawio) | [PNG](05-ttl-states.png) | [有効期限の仕様](../commands.md#有効期限)、[期限判定](../../internal/store/store.go#L43)、[TTL](../../internal/store/store.go#L88) |
| Store のデータ構造 | [drawio](06-store.drawio) | [PNG](06-store.png) | [Store の型と初期化](../../internal/store/store.go#L8)、[テスト](../../internal/store/store_test.go) |

## 実装段階

| 段階 | 確認結果 |
| --- | --- |
| 実装済みの部品 | RESP2 の要求解析と応答生成、`PING`・`SET`・`GET`・`DEL`・`EXPIRE`・`TTL` のディスパッチ、Store の単一 Mutex と遅延削除。 |
| v0.1 の未接続部分 | `handleConnection` は骨組み。TCP 待受、接続ごとの受信順処理、プロトコルエラー時の切断、起動エントリーポイント、`-addr`、シグナル終了は仕様に記載されている。接続の処理単位や終了時の同期手段は図では具体化していない。 |
| 後続の実装項目 | systemd ユニット、ログ、HTTP メトリクス、負荷試験と障害復旧の検証、デモアプリ。[ロードマップ](../roadmap.md)・[観測仕様](../observability.md)・[検証仕様](../validation.md) |
| 拡張候補 | 保存と期限の一括設定。ロック方式や期限切れ削除方式の変更は比較検証の候補。方式の選択は未確定。[コマンド仕様](../commands.md#有効期限)・[設計](../architecture.md#拡張する際の方針) |
| 今回の仕様範囲外 | 永続化、レプリケーション、クラスタリング、認証、TLS、トランザクション、Pub/Sub、追加データ型、RESP3、設定ファイル、容量に応じた削除。[仕様概要](../SPEC.md#対応範囲) |

## 仕様と実装の差分

| 項目 | 仕様 | 現在の実装・影響 |
| --- | --- | --- |
| `GET`・`SET` のキー長 | 1 KiB 超で `-ERR key or value too large`。状態を変更しない。 | 両分岐にキー長検証がなく、RESP2 で受理できる 1 KiB 超のキーでも Store を呼ぶ。`DEL`・`EXPIRE`・`TTL` には上限チェックがある。[コマンド仕様](../commands.md)・[コマンド処理](../../internal/server/command.go#L32) |
| `SET` 時の期限判定 | 対象キーの期限切れを判定する。 | `Store.Set` は時刻を参照せず、値の上書きと期限の解除を同じロック内で行う。成功後の値と期限は仕様どおりで、期限切れ判定の手順に差がある。[有効期限の仕様](../commands.md#有効期限)・[Store.Set](../../internal/store/store.go#L29) |
| コマンド名の正規化 | 大文字小文字を同一視する範囲は ASCII。 | `strings.ToUpper` は Unicode にも作用する。たとえば `ſET`（U+017F で始まるコマンド名）は `SET` 分岐に入る。[通信仕様](../protocol.md#要求)・[コマンド処理](../../internal/server/command.go#L16) |
| TCP 統合 | TCP 上でコマンドを処理し、要求間 EOF・途中の EOF・プロトコルエラーを区別する。 | `ReadCommand` は要求間 EOF と途中の EOF を区別する。TCP 経由の応答・接続維持・切断および起動終了は未実装。[通信仕様](../protocol.md)・[ReadCommand](../../internal/resp/reader.go#L19)・[handleConnection](../../internal/server/connection.go#L9) |

### 仕様内で整理が必要な点

`SET` の値と RESP2 の各 bulk string に同じ 1 MiB 上限がある。値がこれを超えると、現在の `ReadCommand` はコマンド判定の前に解析エラーを返す。通信仕様の「プロトコルエラーを返して切断」とコマンド仕様の「サイズ超過のコマンドエラー」のどちらを TCP 上で期待するかは、両規定が重なる場合の扱いとして明文化されていない。接続処理が未実装のため、実際の TCP 応答は未確認。[通信仕様](../protocol.md#要求)・[コマンド仕様](../commands.md)・[RESP2 の長さ検証](../../internal/resp/reader.go#L68)

## 確認結果

- `go test -race ./internal/resp ./internal/store` は成功した。
- `go test ./...` は既存の `internal/server/connection.go:11:1: missing return` で失敗した。TCP を含む v0.1 の受け入れ条件は未検証。[受け入れ条件](../validation.md#v01-の受け入れ条件)
