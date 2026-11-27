# コマンド仕様

キーと値はバイト列として扱う。空のキー・空の値も有効。内部では Go の `string` をバイト列の保管に使ってよい。キーは最大 1 KiB、値は最大 1 MiB とする。制限超過の `SET`、キーを受け取るコマンドは `-ERR key or value too large\r\n` を返し、状態を変えない。

| コマンド | 引数 | 成功応答 | 動作 |
| --- | --- | --- | --- |
| `PING` | なし、または `message` | 引数なしは `+PONG`、引数ありは message の bulk string | 接続確認。状態は変えない |
| `SET` | `key value` | `+OK` | 新規作成または上書き。既存の有効期限を解除する |
| `GET` | `key` | 値の bulk string、存在しなければ null bulk string | 値を読む |
| `DEL` | `key [key ...]` | 削除したキーの個数 | 重複キーは 1 回だけ数える。期限切れキーは数えない |
| `EXPIRE` | `key seconds` | 設定・削除できたら `:1`、存在しなければ `:0` | 秒単位の相対期限を設定。`seconds <= 0` なら即時削除 |
| `TTL` | `key` | 残り秒数、期限なしは `:-1`、存在しなければ `:-2` | 正の残り時間は秒未満を切り捨てるため `:0` もあり得る |

- `seconds` は符号付き 64 bit の十進整数のみ。正の値は Go の `time.Duration` に秒単位で変換できる上限（9,223,372,036 秒）まで受け付ける。形式不正、範囲外、正の値がこの上限を超える場合は `-ERR invalid expire time\r\n` とし、状態を変えない。
- 不明なコマンドは `-ERR unknown command\r\n`。引数個数違いは `-ERR wrong number of arguments\r\n`。空のコマンド名も不明なコマンドとして扱う。
- `DEL` は渡されたすべてのキーのサイズを検証してから削除する。どれかが制限超過なら一切削除しない。

## 有効期限

サーバーの現在時刻に指定秒数を足して期限を決める。期限時刻に達したキーは存在しないものとして扱う。`GET`、`DEL`、`EXPIRE`、`TTL`、`SET` は対象キーの期限切れを判定する。存在しないキーへの `EXPIRE` はキーを作らない。

`SET` と `EXPIRE` は独立した操作であり、その間に別接続からアクセスできる。置き換え可能な API 結果などを保存するデモでは、両方の応答を確認する。`SET` の成功後に `EXPIRE` が実行されなければ、値は期限なしで残る。保存時に期限を一度の操作で設定する機能は将来の拡張候補とする。

- [EXPIRE](https://redis.io/docs/latest/commands/expire/)
- [TTL](https://redis.io/docs/latest/commands/ttl/)

[仕様書一覧](SPEC.md)
