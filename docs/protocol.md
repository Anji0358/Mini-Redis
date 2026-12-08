# 通信仕様

### 要求

- RESP2 の「配列の各要素が bulk string」である形式だけを受け付ける。先頭要素がコマンド名。コマンド名は ASCII の大文字小文字を区別しない。キーと値のバイト列は変換しない。
- 例: `SET foo bar` は `*3\r\n$3\r\nSET\r\n$3\r\nfoo\r\n$3\r\nbar\r\n`。
- TCP の分割受信・複数要求の連結を正しく扱う。bulk string の内容に `\r\n` や NUL が含まれていても長さで読む。空の bulk string は有効。
- 配列長は 1～1024 要素、各 bulk string は最大 1 MiB、要求全体は最大 4 MiB。負の長さ、null bulk string、入れ子配列、整数などの要求型、不正な数字、不正な `\r\n`、上限超過はプロトコルエラーとする。
- 4 MiB は配列・bulk string のヘッダー、ペイロード、すべての CRLF を含む。ヘッダーを含め、読み取り中に要求の残りバイト数を適用する。要求が上限に達しても未完なら、次のバイトや改行を待たずにプロトコルエラーとする。bulk string の宣言長と終端が残りバイト数に収まらない場合は、ペイロードの確保・読み取り前に拒否する。
- プロトコルエラーには `-ERR protocol error\r\n` を返して接続を閉じる。コマンド名不明・引数個数違い・数値引数不正はコマンドエラーとして返し、接続を維持する。
- 要求と要求の間で EOF を受けた場合は正常な切断とする。要求の途中で EOF を受けた場合はプロトコルエラーとする。

### 応答

| 意味 | RESP2 の形式 | 例 |
| --- | --- | --- |
| 成功 | simple string | `+OK\r\n` |
| 文字列値 | bulk string | `$3\r\nbar\r\n` |
| 値なし | null bulk string | `$-1\r\n` |
| 整数 | integer | `:1\r\n` |
| エラー | simple error | `-ERR ...\r\n` |

エラー文言は[コマンド仕様](commands.md)とテストで固定する。エラー本文には改行を含めず、終端の `\r\n` だけを付ける。

- [Redis serialization protocol specification](https://redis.io/docs/latest/develop/reference/protocol-spec/)

[仕様書一覧](SPEC.md)
