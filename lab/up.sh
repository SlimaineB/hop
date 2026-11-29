#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
LAB="$(pwd)"

if ! command -v docker >/dev/null 2>&1; then
  echo "docker is required for the lab" >&2
  exit 1
fi
if docker compose version >/dev/null 2>&1; then
  COMPOSE=(docker compose)
elif command -v docker-compose >/dev/null 2>&1; then
  COMPOSE=(docker-compose)
else
  echo "docker compose is required for the lab" >&2
  exit 1
fi

mkdir -p keys
if [ ! -f keys/id_ed25519 ]; then
  ssh-keygen -q -t ed25519 -N "" -C "hop-lab" -f "$LAB/keys/id_ed25519"
fi
chmod 0600 keys/id_ed25519
chmod 0644 keys/id_ed25519.pub

cat > "$LAB/ssh_config" <<EOF
Host lab-ssh
  HostName 127.0.0.1
  Port 2222
  User hop
  IdentityFile $LAB/keys/id_ed25519
  IdentitiesOnly yes
  StrictHostKeyChecking no
  UserKnownHostsFile /dev/null
  LogLevel ERROR
EOF
chmod 0600 "$LAB/ssh_config"

cat > "$LAB/hop.yaml" <<EOF
ssh_config: $LAB/ssh_config

servers:
  - name: lab-ssh
    ssh: lab-ssh
    env: lab
    tags: [lab, ssh]
    check_ports: [2222]

issues:
  default_provider: jira-lab

providers:
  jira-lab:
    type: jira
    base_url: http://127.0.0.1:8081
    token_env: JIRA_TOKEN
    auth_scheme: bearer
    keywords: [jira, lab]
    defaults:
      project: LAB
  gitlab-lab:
    type: gitlab
    base_url: http://127.0.0.1:8082
    token_env: GITLAB_TOKEN
    auth_scheme: private-token
    keywords: [gitlab, lab]
    defaults:
      project: lab/hop

s3:
  timeout: 8s
  sources:
    - name: lab
      region: us-east-1
      endpoint: http://127.0.0.1:4566
    - name: backup
      region: us-east-1
      endpoint: http://127.0.0.1:4566
      bucket: backups

files:
  timeout: 8s
  sources:
    - name: local
      type: local
      root: $LAB
    - name: vm
      type: scp
      server: lab-ssh
      root: /home/hop
EOF

cat > "$LAB/env.sh" <<EOF
export HOP_CONFIG="$LAB/hop.yaml"
export JIRA_TOKEN=lab-token
export GITLAB_TOKEN=lab-token
export AWS_ACCESS_KEY_ID=test
export AWS_SECRET_ACCESS_KEY=test
export AWS_REGION=us-east-1
export AWS_DEFAULT_REGION=us-east-1
export AWS_EC2_METADATA_DISABLED=true
EOF
chmod 0600 "$LAB/env.sh"

"${COMPOSE[@]}" -f "$LAB/docker-compose.yml" up -d --build

for _ in $(seq 1 60); do
  if timeout 1 bash -c "</dev/tcp/127.0.0.1/8081" 2>/dev/null \
    && timeout 1 bash -c "</dev/tcp/127.0.0.1/8082" 2>/dev/null \
    && timeout 1 bash -c "</dev/tcp/127.0.0.1/2222" 2>/dev/null \
    && timeout 1 bash -c "</dev/tcp/127.0.0.1/4566" 2>/dev/null; then
    break
  fi
  sleep 1
done

for _ in $(seq 1 60); do
  if "${COMPOSE[@]}" -f "$LAB/docker-compose.yml" exec -T s3 \
    awslocal s3api head-object --bucket backups --key db-2026-11-29.sql >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

echo
echo "hop lab is ready."
echo
echo "  source $LAB/env.sh"
echo
echo "  hop issue LAB-1 --print"
echo "  hop issue new \"Lab issue\" --print"
echo "  hop gitlab \"checkout\""
echo "  hop gitlab 1 --print"
echo "  hop gitlab new \"GitLab lab issue\" --print"
echo "  hop vm lab"
echo "  hop server lab-ssh --check"
echo "  hop ssh lab-ssh uptime"
echo "  hop ctr --running"
echo
echo "  hop s3"
echo "  hop s3 ls lab:                    # 63 buckets"
echo "  hop s3 ls lab:artifacts"
echo "  hop s3 ls lab:artifacts/2026"
echo "  hop s3 cat lab:artifacts/README.txt"
echo "  hop s3 cp lab:artifacts/README.txt backup:README.txt"
echo "  hop s3 cp lab:artifacts/README.txt vm:README.txt"
echo "  hop s3 cp vm:README.txt lab:artifacts/from-vm.txt"
echo "  hop s3 cp lab:artifacts/large.bin ./large.bin --part-concurrency 16"
echo "  hop s3 cp -r lab:artifacts/bulk ./bulk --concurrency 16"
echo "  hop s3 serve lab:artifacts"
echo "  hop web                          # /files: search all S3 buckets, drag between lab, vm and local"
echo
echo "Config: $LAB/hop.yaml"
echo "SSH:    ssh -F $LAB/ssh_config lab-ssh"
echo "S3:     http://127.0.0.1:4566 (LocalStack, 63 buckets incl. lab-{dev,staging,prod}-*)"
echo "Stop:   $LAB/down.sh"
