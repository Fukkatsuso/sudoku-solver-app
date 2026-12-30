# Sudoku Solver App

[![Deploy](https://github.com/Fukkatsuso/sudoku-solver-app/actions/workflows/deploy.yml/badge.svg)](https://github.com/Fukkatsuso/sudoku-solver-app/actions/workflows/deploy.yml)

任意の数独問題を解いてくれるWebアプリ

## Start

```sh
$ docker compose up
```

の後，<http://localhost:8080>を開く

## Deploy

### GCP Cloud Run

mainブランチへのpushで，[deploy.yml](.github/workflows/deploy.yml)がCloud Runへデプロイする．
認証には[Workload Identity Federation](https://cloud.google.com/iam/docs/workload-identity-federation)を使い，サービスアカウントキーは発行しない．

前提: Artifact Registryのリポジトリ`sudoku-solver`(`asia-northeast1`)と，Cloud Runのサービス`sudoku-solver`(公開設定済み)があること

1. GCPのリソースを作成

   ```sh
   gcloud auth login
   GCP_PROJECT=プロジェクトID GCP_REGION=リージョン ./scripts/setup-workload-identity.sh
   ```

2. リポジトリのSecretsを登録
   - GCP_PROJECT: プロジェクトID
   - GCP_REGION: リージョン
   - GCP_WORKLOAD_IDENTITY_PROVIDER, GCP_DEPLOY_SERVICE_ACCOUNT, GCP_RUNTIME_SERVICE_ACCOUNT: 1の出力に表示される値
3. mainブランチにpush

### GitHub Actionsの更新

アクションのバージョンは`.github/workflows/actions.lock`でコミットに固定している．`uses:`を変更したら[gh actions-lock](https://github.com/github/gh-actions-lock)を実行し，更新されたファイルもコミットする．

## TODO

- pushからデプロイ，マージまでのフローを整理
- viewsをコンポーネント分割
- 操作を戻す機能
- テーブル内の同じ数字を修飾する機能
- メモ書き機能
- OCRの精度向上

## References

- [gocv/opencv - Docker container with OpenCV 4.x](https://hub.docker.com/r/gocv/opencv)
- [tesseract installation](https://github.com/tesseract-ocr/tessdoc/blob/main/Installation.md)
