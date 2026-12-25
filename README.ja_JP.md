<h1 align="center"><img src="./www/docs/public/logo.png" width="28" height="28" alt=""> Wox</h1>

<p align="center"><strong>デスクトップのすべてを、ショートカットひとつで。</strong></p>

<p align="center">
  <strong>Windows</strong>・<strong>macOS</strong>・<strong>Linux</strong> 向けのオープンソース・クロスプラットフォームランチャー（Raycast / Alfred の代替）。<br>
  ネイティブ GPU レンダリング · 通常メモリ約 150 MB · WebAssembly サンドボックス対応の 100+ プラグイン
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/746?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-746" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/repositories/746" alt="Wox on Trendshift" width="168" height="37"/></a>
</p>

<p align="center">
  <a href="https://github.com/Wox-launcher/Wox/actions"><img src="https://github.com/Wox-launcher/Wox/actions/workflows/build.yml/badge.svg?branch=master" alt="Build status"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/v/release/Wox-launcher/wox" alt="GitHub release"></a>
  <a href="https://github.com/Wox-launcher/Wox/releases"><img src="https://img.shields.io/github/downloads/Wox-launcher/Wox/total.svg" alt="Downloads"></a>
</p>

<p align="center">
  <strong><a href="https://github.com/Wox-launcher/Wox/releases/latest">Wox をダウンロード</a></strong> ·
  <a href="#インストール">クイックインストール</a> ·
  <a href="https://www.woxlauncher.com/store/plugins">100+ プラグインを見る</a> ·
  <a href="https://www.woxlauncher.com/">ドキュメント</a>
</p>

<p align="center">
  <a href="./README.md">English</a> · <a href="./README.zh_CN.md">简体中文</a> · <strong>日本語</strong>
</p>

<p align="center">
  <img src="./screenshots/readme-widgets.webp" width="840" alt="株価チャート、音楽コントロール、AI 使用量ゲージ、世界時計、Hacker News を表示する Wox ホームウィジェット">
</p>

<p align="center">
  <sub>カスタマイズ可能なリアルタイム<a href="https://www.woxlauncher.com/blog/homepage-widgets.html">ホームウィジェット</a> — 文字を入力する前に、株価・音楽・AI 使用量・世界時計・Hacker News をひと目で確認できます。</sub>
</p>

## Wox が選ばれる理由

- **真のクロスプラットフォーム＆ネイティブの軽快さ** — Windows・macOS・Linux で統一されたキーボード中心の操作感。Electron を使わずネイティブ GPU レンダリングで動作し、通常メモリ使用量は約 150 MB。
- **ライブ・ホームウィジェット** — よく使う検索結果の上に、株価・システム負荷・メディア操作・AI 使用量ゲージ・世界時計・サードパーティ製プラグインのカードを自由に配置できます。
- **強力な標準機能をペイウォールなしで** — 200 万件超のファイル高速検索＆ネイティブプレビュー、OCR 対応のクリップボード＆スクリーンショット履歴、インライン対話型ターミナル、自分の API キーで使える AI チャットをすべて内蔵。
- **WebAssembly サンドボックス対応の 100+ プラグイン** — インストール前にプラグインのアクセス先ドメインや権限を確認可能。オンデマンド起動とプラグイン単位の CPU/メモリ監視にも対応します。

## 動作デモ

https://github.com/user-attachments/assets/15ad1370-bbc0-4f96-8729-56fcc769c41c

## 日常のワークフロー

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>200 万件超のファイル検索とネイティブプレビュー</strong>
      <p><code>f *.jpeg</code> と入力して矢印キーで移動するだけで、画像・PDF・音声・動画を即座にプレビューできます。</p>
      <img src="./screenshots/readme-file-preview.webp" alt="239 万ファイルから瞬時に検索し選択中の壁紙をプレビューする画面">
    </td>
    <td width="50%" valign="top">
      <strong>プレビュー内で対話型ターミナルを実行</strong>
      <p><code>&gt; htop</code>（Bash、Zsh、PowerShell、Python、Node 対応）と入力すると、プレビュー画面でそのまま対話セッションを実行し履歴も保存されます。</p>
      <img src="./screenshots/interactive_shell.webp" alt="Wox のプレビューパネル内で動作する対話型 htop セッション">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>OCR 対応クリップボード＆スクリーンショット履歴</strong>
      <p><code>cb</code> や <code>screenshot</code> でリンク・テキスト・画像を検索。画像内の文字も OCR でヒットし、<kbd>Enter</kbd> でそのまま貼り付けられます。</p>
      <img src="./screenshots/readme-clipboard.webp" alt="画像・テキスト・GitHub リッチリンクプレビューカードを表示するクリップボード履歴">
    </td>
    <td width="50%" valign="top">
      <strong>自分のキーで使える AI チャット（BYOK）</strong>
      <p><code>chat</code> で OpenAI・Claude・Gemini・DeepSeek やローカルモデルと会話。<code>/</code> でスキルを呼び出し、<code>@</code> でファイル添付やプラグイン連携ができます。</p>
      <img src="./screenshots/readme-chat.webp" alt="ロンドンの天気を Markdown 形式で回答する Wox AI チャット">
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>アプリ起動とリアルタイムリソース監視</strong>
      <p><code>app</code> で起動中アプリの CPU・メモリ使用量を見ながら切り替え可能。<code>time in new york</code> や <code>100 usd to eur</code> も即座に計算します。</p>
      <img src="./screenshots/readme-app.webp" alt="macOS で起動中アプリの CPU とメモリ使用量を表示する Wox">
    </td>
    <td width="50%" valign="top">
      <strong>絵文字ピッカー＆便利な内蔵ツール</strong>
      <p><code>emoji</code> で見やすいグリッドから素早く選択。電卓、単位・通貨換算、ファイルダイアログの Quick Jump も標準搭載しています。</p>
      <img src="./screenshots/readme-emoji.webp" alt="よく使う絵文字と全絵文字グリッドを表示する Wox 絵文字ピッカー">
    </td>
  </tr>
</table>

> **その他の標準機能：** スニペット（Snippets）、ウィンドウ管理、OCR 対応スクリーンショット＆画面録画、選択テキストへの AI コマンド、オプションのエンドツーエンド暗号化クラウド同期。

## 100+ プラグインと WebAssembly サンドボックス

GitHub、1Password、Obsidian、Todoist、Raindrop.io、Notes、翻訳など普段のツールをひとつのキーボード操作に統合。`wpm install` で[プラグインストア](https://www.woxlauncher.com/store/plugins)を閲覧できます。

**緑色の「Sandboxed」シールドが目印です。** サンドボックスプラグインは Wox 内蔵の WebAssembly ランタイム上で動作し、デフォルトではローカルファイル・環境変数・生のネットワークソケットに直接アクセスできません。インストール前に必要な権限を確認でき、**Privacy** 設定から許可ドメインやフォルダをいつでも確認・取り消し可能。アイドル時は自動スリープしてメモリを節約します。

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>リッチなプラグインワークフロー</strong>
      <p>GitHub の Issue 検索、Markdown プレビュー、返信やクローズをキーボードだけで完結。許可されていないドメインへの通信は Wox がブロックします。</p>
      <img src="./screenshots/readme-github-issues.webp" alt="担当中の Issue 一覧と返信・リンクコピー・クローズなどのアクションを表示する GitHub プラグイン">
    </td>
    <td width="50%" valign="top">
      <strong>透明な権限管理とリソース制御</strong>
      <p>緑のシールドで WASM サンドボックスプラグインを一目で識別し、プラグインごとの CPU・メモリ使用量の監視やアイドル自動停止を行えます。</p>
      <img src="./screenshots/plugin_processes.png" alt="緑のサンドボックスシールド、プラグイン別 CPU/メモリ使用量、アイドル終了設定を表示する Plugin Processes 画面">
    </td>
  </tr>
</table>

プラグインは **Rust (WebAssembly)**・**Node.js**・**Python** で開発できます：
[サンドボックスの仕組み](https://www.woxlauncher.com/blog/wasm-plugins.html) · [100+ プラグインを見る](https://www.woxlauncher.com/store/plugins) · [プラグインを開発する](https://www.woxlauncher.com/development/)

## テーマ

ダーク・ライト・半透明グラス・カスタムボーダーなど **22+ のコミュニティテーマ**から選択でき、独自テーマの作成も可能です。

<p align="center">
  <img src="./screenshots/readme-theme-green.webp" width="31.5%" alt="ミント色の枠線を備えたダークグリーンテーマ">
  <img src="./screenshots/readme-theme-knit.webp" width="30.88%" alt="編み目模様の枠線を備えたライトな Knit テーマ">
  <img src="./screenshots/readme-theme-dark.webp" width="33.44%" alt="ティール色の選択ハイライトを備えたダークスレートテーマ">
</p>

[テーマ一覧を見る](https://www.woxlauncher.com/store/themes)

## インストール

[**最新リリースをダウンロード（Windows / macOS / Linux）**](https://github.com/Wox-launcher/Wox/releases/latest)

### パッケージマネージャー

| プラットフォーム | 方法 | コマンド |
| --- | --- | --- |
| macOS, Linux x64 | Homebrew | `brew install --cask wox` |
| Windows | Winget | `winget install -e --id Wox.Wox` |
| Windows | Scoop | `scoop install extras/wox` |
| Windows | Chocolatey | `choco install wox` |
| Arch Linux | AUR | `yay -S wox-bin` |

<details><summary>スクリプトでインストール</summary>

**Windows PowerShell**

```powershell
irm https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/windows.ps1 | iex
```

**macOS**

```bash
curl -q -fsSL --proto-redir '=https' https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/macos.sh | bash
```

**Linux x64**

```bash
curl -q -fsSL --proto-redir '=https' https://raw.githubusercontent.com/Wox-launcher/Wox/master/scripts/install/linux.sh | bash
```

要件やアンインストール手順は[インストールガイド](https://www.woxlauncher.com/guide/installation.html#install-script)をご覧ください。[GitHub でスクリプトを見る](scripts/install)。

</details>

## コントリビュート

Issue・Discussion・Pull Request での貢献を歓迎します。

- [Reddit](https://www.reddit.com/r/WoxLauncher/)
- [Discord](https://discord.gg/xHAjaCdu4d)
- [Discussions](https://github.com/Wox-launcher/Wox/discussions)
- [Issues](https://github.com/Wox-launcher/Wox/issues)
- [Pull requests](https://github.com/Wox-launcher/Wox/pulls)

## セキュリティとプライバシー

- セキュリティ上の脆弱性を発見した場合は、公開 Issue を立てず [Security Policy](./SECURITY.md) に従って非公開で報告してください。
- ローカルログ、診断サマリー、クラッシュアーカイブ、匿名利用統計の詳細は [Data and Privacy](./DATA_AND_PRIVACY.md) をご覧ください。

## スポンサー

<table>
  <tr>
    <td width="60" align="center">
      <img src="https://github.com/SignPath.png" width="40" alt="SignPath">
    </td>
    <td>
      Windows 向けの無料コード署名は <a href="https://signpath.io">SignPath.io</a> により提供され、証明書は <a href="https://signpath.org">SignPath Foundation</a> から発行されています。
    </td>
  </tr>
</table>

## プロジェクトのアクティビティ

![Repobeats analytics](https://repobeats.axiom.co/api/embed/1d640adea6ab4acf0b5c7142d256ccd61e97ad30.svg "Repobeats analytics image")
