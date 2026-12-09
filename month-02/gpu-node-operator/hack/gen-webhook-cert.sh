#!/bin/bash
# 为准入 Webhook 签发证书，分三步：
#   1. 生成一个自签 CA；
#   2. 用 CA 给 Webhook 的 Service 名字签一张服务端证书；
#   3. 证书装进 Secret（Operator 容器挂载它），CA 写进 ValidatingWebhookConfiguration（API server 用它验证 Webhook）。
# 在装了 kubectl 和 openssl 的机器上运行：bash hack/gen-webhook-cert.sh
set -euo pipefail

NS=gpu-ops
SVC=gpu-node-operator-webhook
# 脚本后面会切换到临时目录，所以先把项目根目录记成绝对路径。
ROOT=$(cd "$(dirname "$0")/.." && pwd)
DIR=$(mktemp -d)
cd "$DIR"

# 1. CA：私钥 + 自签证书
openssl genrsa -out ca.key 2048 2>/dev/null
openssl req -x509 -new -key ca.key -sha256 -days 365 -out ca.crt -subj "/CN=gpu-node-operator-ca"

# 2. 服务端私钥、证书签名请求，SAN 里写上 API server 会用来访问的所有名字
openssl genrsa -out tls.key 2048 2>/dev/null
cat > tls.cnf <<EOF
[req]
distinguished_name = dn
prompt = no
[dn]
CN = $SVC.$NS.svc
[ext]
subjectAltName = DNS:$SVC,DNS:$SVC.$NS,DNS:$SVC.$NS.svc,DNS:$SVC.$NS.svc.cluster.local
EOF
openssl req -new -key tls.key -out tls.csr -config tls.cnf
openssl x509 -req -in tls.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out tls.crt -days 365 -sha256 -extensions ext -extfile tls.cnf 2>/dev/null

# 3. Secret 和 Webhook 配置
kubectl -n "$NS" create secret tls gpu-node-operator-webhook-cert --cert=tls.crt --key=tls.key --dry-run=client -o yaml | kubectl apply -f -
CA=$(base64 -w 0 ca.crt)
sed "s|REPLACE_WITH_CA_BUNDLE|$CA|" "$ROOT/deploy/webhook.yaml" | kubectl apply -f -
echo "done. Secret gpu-ops/gpu-node-operator-webhook-cert created, CA written into ValidatingWebhookConfiguration"
