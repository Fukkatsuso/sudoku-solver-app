#!/usr/bin/env bash
# GitHub Actions からサービスアカウントキーなしでデプロイするための GCP リソースを作成する。
# 作成済みのリソースはそのまま使うので，途中で失敗しても再実行できる。
#
# 使い方:
#   GCP_PROJECT=... GCP_REGION=... ./scripts/setup-workload-identity.sh
set -euo pipefail

: "${GCP_PROJECT:?プロジェクトIDを指定してください}"
: "${GCP_REGION:?Cloud Runのリージョンを指定してください}"

SERVICE=sudoku-solver
AR_REPOSITORY=sudoku-solver
AR_LOCATION=asia-northeast1
POOL=github
PROVIDER=sudoku-solver-app
DEPLOY_SA="sudoku-solver-deploy@${GCP_PROJECT}.iam.gserviceaccount.com"
RUNTIME_SA="sudoku-solver-run@${GCP_PROJECT}.iam.gserviceaccount.com"

# 名前は第三者に再取得されうるため，不変の数値IDでリポジトリを特定する
# (gh api repos/Fukkatsuso/sudoku-solver-app --jq .id)
REPOSITORY_ID=273175739
WORKFLOW_REF="Fukkatsuso/sudoku-solver-app/.github/workflows/deploy.yml@refs/heads/main"

export CLOUDSDK_CORE_PROJECT="$GCP_PROJECT"
export CLOUDSDK_CORE_DISABLE_PROMPTS=1

gcloud services enable \
  iam.googleapis.com iamcredentials.googleapis.com sts.googleapis.com \
  run.googleapis.com artifactregistry.googleapis.com

# --- サービスアカウント ---
create_service_account() {
  gcloud iam service-accounts describe "$1" >/dev/null 2>&1 ||
    gcloud iam service-accounts create "${1%%@*}" --display-name="$2"
}
create_service_account "$DEPLOY_SA" "sudoku-solver deploy (GitHub Actions)"
# アプリは GCP の API を使わないため，実行用アカウントにはロールを付与しない
create_service_account "$RUNTIME_SA" "sudoku-solver runtime (Cloud Run)"

# --- Workload Identity Pool / Provider ---
gcloud iam workload-identity-pools describe "$POOL" --location=global >/dev/null 2>&1 ||
  gcloud iam workload-identity-pools create "$POOL" --location=global \
    --display-name="GitHub Actions"

# main ブランチの deploy.yml から発行されたトークンだけを受け入れる
gcloud iam workload-identity-pools providers describe "$PROVIDER" \
  --location=global --workload-identity-pool="$POOL" >/dev/null 2>&1 ||
  gcloud iam workload-identity-pools providers create-oidc "$PROVIDER" \
    --location=global --workload-identity-pool="$POOL" \
    --issuer-uri="https://token.actions.githubusercontent.com" \
    --attribute-mapping="google.subject=assertion.sub,attribute.repository_id=assertion.repository_id,attribute.workflow_ref=assertion.workflow_ref" \
    --attribute-condition="assertion.repository_id == '${REPOSITORY_ID}' && assertion.workflow_ref == '${WORKFLOW_REF}'"

POOL_NAME=$(gcloud iam workload-identity-pools describe "$POOL" --location=global --format="value(name)")

# --- 権限 ---
gcloud iam service-accounts add-iam-policy-binding "$DEPLOY_SA" \
  --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/${POOL_NAME}/attribute.repository_id/${REPOSITORY_ID}" >/dev/null

gcloud artifacts repositories add-iam-policy-binding "$AR_REPOSITORY" \
  --location="$AR_LOCATION" \
  --role=roles/artifactregistry.writer \
  --member="serviceAccount:${DEPLOY_SA}" >/dev/null

gcloud run services add-iam-policy-binding "$SERVICE" \
  --region="$GCP_REGION" \
  --role=roles/run.developer \
  --member="serviceAccount:${DEPLOY_SA}" >/dev/null

gcloud iam service-accounts add-iam-policy-binding "$RUNTIME_SA" \
  --role=roles/iam.serviceAccountUser \
  --member="serviceAccount:${DEPLOY_SA}" >/dev/null

cat <<EOF

完了しました。次のコマンドでリポジトリの Secrets を登録してください。

gh secret set GCP_WORKLOAD_IDENTITY_PROVIDER --body '${POOL_NAME}/providers/${PROVIDER}'
gh secret set GCP_DEPLOY_SERVICE_ACCOUNT --body '${DEPLOY_SA}'
gh secret set GCP_RUNTIME_SERVICE_ACCOUNT --body '${RUNTIME_SA}'
EOF
