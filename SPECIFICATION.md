# SPECIFICATION

## hn-tui: Hacker News terminal client

Hacker News を閲覧するためのターミナル UI クライアント。ブラウザ版 HN に近い情報密度で、キーボードのみで高速に操作できることを目指す。

---

## 1. 技術スタック

- 言語: Go (1.22 以上)
- TUI: [bubble tea](https://github.com/charmbracelet/bubbletea) + [lipgloss](https://github.com/charmbracelet/lipgloss) + [bubbles](https://github.com/charmbracelet/bubbles)
- HTTP: 標準 `net/http`
- クリップボード: [`github.com/atotto/clipboard`](https://github.com/atotto/clipboard)
- API: Hacker News Firebase API
  - ベース URL: `https://hacker-news.firebaseio.com/v0`
  - トップストーリー: `GET /topstories.json`
  - アイテム: `GET /item/<id>.json`
- モジュールパス: `github.com/<user>/hn-tui`（適宜決定）

---

## 2. データ取得

### 2.1 取得対象
- 起動時に `topstories.json` から上位 **50件** の ID を取得する。
- 各 ID に対し `item/<id>.json` を並列に取得する。

### 2.2 並列度・信頼性
- 同時接続数は最大 **10** に制限する（`golang.org/x/sync/semaphore` か自前の worker pool）。
- リクエストタイムアウトは **10 秒**。
- 失敗したアイテムはプレースホルダ（タイトル `<failed to load>`）として表示し、全体の描画はブロックしない。
- リトライは行わない（ユーザー操作での再読み込みで対応）。

### 2.3 キャッシュ
- プロセス内メモリキャッシュのみ。ディスク永続化はしない。
- 一度取得した item は再表示時に再リクエストしない。

### 2.4 除外
- `dead` または `deleted` フラグが立っているアイテムは一覧・ツリーから除外する（コメントツリーでは「[deleted]」として深さだけ保持）。

---

## 3. 画面

### 3.1 トピック一覧画面（起動時の画面）

ブラウザ版 HN に準拠したレイアウト。1 トピックにつき 2 行を使用する。

```
  1. <title> (<domain>)
     <points> points by <author> <time ago> | <n> comments
  2. ...
```

- `<domain>`: URL のホスト部分のみ。`url` フィールドが無い場合（Ask HN / Show HN 等）はドメインを省略し括弧も出さない。
- `<time ago>`: 相対時刻。`< 60 min` → `N minutes ago`、`< 24 h` → `N hours ago`、それ以上 → `N days ago`。
- `<n> comments`: `descendants` フィールドの値。存在しなければ `0`。
- メタデータ行（`<points> points by ...` の行）は ANSI faint 属性（`ESC[2m` / lipgloss `Faint(true)`）で淡く表示し、タイトルより弱く見せる。文字サイズ自体はターミナル仕様上変更できないため faint で代用する。
- タイトルは bright なしのデフォルト色、ドメイン部（`(<domain>)`）は ANSI 4 （blue）、番号は ANSI 3 （yellow）を使う。
- 選択中トピックは reverse video で強調表示する。
- タイトル等が画面幅を超える場合は末尾を `…` で省略する（折り返しはしない）。

### 3.2 コメント画面

一覧で Enter されたトピックの詳細とコメントツリー。

ヘッダ（1 ストーリー分）:
```
<title>
<url>
<points> points by <author> <time ago> | <n> comments
```

ツリー本体:
- 初期状態では **第一階層のコメントのみ** を展開表示する。第二階層以降は「折りたたみ」扱い。
- 折りたたまれているコメントには先頭に `▶`、展開中には `▼`、子を持たないコメントには空白を表示する。
- 各コメントの先頭行は `<author> <time ago>`。faint 属性で表示する。`<author>` には ANSI 2 （green）を使う。本文は翌行以降に表示。
- 深さ 1 段につき **2 スペース** のインデント。
- 本文は HTML を含むためプレーンテキストに整形する:
  - `<p>` → 空行 + 改行
  - `<i>`, `<b>`, `<pre>`, `<code>` → タグ除去（中身はそのまま）
  - `<a href="X">Y</a>` → `Y (X)`。Y と X が同一なら `X` のみ。
  - HTML エンティティは `html.UnescapeString` でデコード
- コメント本文は画面幅に合わせてワードラップする（インデント込み）。
- 選択中コメントは端末の reverse video で強調表示。

---

## 4. キーバインド

共通:
| キー | 動作 |
|------|------|
| `Ctrl-c` | アプリ終了 |
| `r` | 現在画面のデータを再取得 |

トピック一覧:
| キー | 動作 |
|------|------|
| `j` / `k` | 選択を 1 つ下 / 上へ |
| `g` / `G` | 先頭 / 末尾へ |
| `Ctrl-n` / `Ctrl-p` | 画面を 1 行スクロール（選択追従: §5 参照） |
| `Enter` | 選択トピックのコメント画面へ遷移 |
| `o` | 選択トピックの URL を既定ブラウザで開く（`url` が無ければ no-op） |
| `y` | 選択トピックの URL をクリップボードにコピー（`url` が無ければ HN のコメントページ URL `https://news.ycombinator.com/item?id=<id>`）。ステータスバーに `Copied` と表示 |
| `q` | アプリ終了 |

コメント画面:
| キー | 動作 |
|------|------|
| `j` / `k` | 展開済みコメント間を 1 つ下 / 上へ |
| `l` | 選択中の折りたたみを 1 段階展開 |
| `h` | 選択中のコメントを折りたたみ、親へ移動 |
| `Ctrl-n` / `Ctrl-p` | 画面を 1 行スクロール（選択追従: §5 参照） |
| `y` | 表示中ストーリーの URL をクリップボードにコピー（振る舞いは一覧画面の `y` と同一） |
| `q`, `Esc`, `Backspace` | トピック一覧へ戻る |

未定義のキーは無視する（ビープ等もしない）。

---

## 5. スクロールと選択の追従

`Ctrl-n` / `Ctrl-p` でスクロールした際、以下を満たすこと:

- 選択行が画面の表示範囲から外れそうになったら、選択を画面内にある最も近い候補（トピック or 展開中コメント）に移動させる。
- これにより `j` / `k` を押したときに「画面が大きくジャンプする」挙動を避ける。
- `j` / `k` 単体では、選択が画面端に達したときのみビューポートを必要量だけスクロールする。

---

## 6. 非機能要件

- **色**: ターミナルのカラースキームを尊重するため、**ANSI 16 色 (0-15)** のみ使用する。lipgloss では `lipgloss.Color("1")` のように 0-15 の文字列で指定すること。`#RRGGBB`、256 色 (`"208"` 等)、`AdaptiveColor` は使わない（テーマを無視して固定色になるため）。強調は reverse / bold / faint と組み合わせてよい。
- **ログ**: stdout を TUI が占有するため、ログはファイル（`./hn-tui.log`、環境変数 `HN_TUI_LOG` で上書き可）または `-debug` フラグ時のみ stderr に出す。デフォルトはログ出力なし。
- **エラー表示**: 画面最下部のステータスバー（1行）に直近のエラーメッセージを表示。操作で自動的にクリア。
- **ローディング**: 起動直後およびコメント画面遷移直後、データ取得完了までステータスバーに点字（Braille）スピナー + ` Loading` を表示する。
  - フレーム: `⠋ ⠙ ⠹ ⠸ ⠼ ⠴ ⠦ ⠧ ⠇ ⠏`を 80ms 間隔でループ。
  - 実装は bubbles の [`spinner`](https://github.com/charmbracelet/bubbles/tree/master/spinner) パッケージの `spinner.Dot` を使う。
- **キーガイド**: ステータスバーのすぐ上に 1 行、現在画面で使える主要キーを faint で表示する。
  - 一覧画面例: `j/k move  ⏎ open  o browser  y copy  r reload  q quit`
  - コメント画面例: `j/k move  l expand  h collapse  y copy  r reload  q back`
  - 画面幅を超える場合は末尾を省略する。

---

## 7. 開発プロセス

- Git で管理し、機能単位（一覧表示 / コメント取得 / キーバインド 等）でコミットを分割する。
- コミットメッセージは英語、[Conventional Commits](https://www.conventionalcommits.org/) 準拠
  （`feat:`, `fix:`, `refactor:`, `docs:`, `chore:` 等）。
- 外部サービスに依存しないロジック（時刻整形・HTML サニタイズ・ツリー走査）にはユニットテストを書く。
- HTTP 層はインターフェースで抽象化し、テストではスタブを注入する。

---

## 8. 受け入れ基準（AC）

- [ ] 起動すると 3 秒以内にトップ 30 件のタイトルが表示される（通信状況による）。
- [ ] `j`/`k` で選択が移動し、画面外に出るときだけスクロールする。
- [ ] `Enter` でコメント画面に遷移し、第一階層コメントのみが展開表示される。
- [ ] `l` で子コメントが展開され、`h` で折りたたまれて親へ選択が戻る。
- [ ] `Ctrl-n`/`Ctrl-p` のスクロール後、`j`/`k` を押しても画面が大きくジャンプしない。
- [ ] `q` で常に正常終了する（端末状態が壊れない）。
- [ ] `url` の無いストーリー、`deleted`/`dead` コメントでクラッシュしない。
