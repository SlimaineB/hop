#!/usr/bin/env bash
set -euo pipefail

bucket() {
  awslocal s3api head-bucket --bucket "$1" >/dev/null 2>&1 \
    || awslocal s3api create-bucket --bucket "$1" >/dev/null
}

buckets=(artifacts backups empty)

# A larger inventory for testing S3 search in the UI. Each service gets four
# bucket kinds per environment, for 60 buckets on top of the three above.
for env in dev staging prod; do
  for service in checkout billing search auth notifications; do
    for kind in logs backups artifacts events; do
      buckets+=("lab-$env-$service-$kind")
    done
  done
done

# Bucket creation is slow on LocalStack; create in parallel to keep lab startup
# reasonable while staying idempotent.
export -f bucket
printf '%s\n' "${buckets[@]}" | xargs -P 8 -n 1 bash -c 'set -e; bucket "$1"' _

cat > /tmp/README.txt <<'EOF'
hop S3 lab
==========

This object lives in the local LocalStack S3 endpoint.
Try:
  hop s3
  hop s3 ls lab:artifacts
  hop s3 cat lab:artifacts/README.txt
  hop s3 cp lab:artifacts/README.txt backup:README.txt
  hop s3 serve lab:artifacts
EOF

cat > /tmp/build.json <<'EOF'
{"service":"checkout","version":"2026.11.29","commit":"lab","env":"lab"}
EOF

cat > /tmp/app.log <<'EOF'
2026-11-29T10:00:00Z INFO  checkout started
2026-11-29T10:00:01Z WARN  slow upstream (1200ms)
2026-11-29T10:00:02Z INFO  request ok
EOF

cat > /tmp/app-old.log <<'EOF'
2026-11-28T21:00:00Z INFO  checkout started
2026-11-28T21:00:03Z ERROR upstream timeout
EOF

cat > /tmp/db.sql <<'EOF'
-- synthetic backup for the hop lab
CREATE TABLE orders (id integer primary key, total numeric);
INSERT INTO orders VALUES (1, 42.00), (2, 12.50);
EOF

# 64 MiB object to exercise multipart upload/download and part concurrency.
dd if=/dev/zero of=/tmp/large.bin bs=1M count=64 status=none

mkdir -p /tmp/bulk
for i in $(seq 1 20); do
  printf 'bulk object %02d\n' "$i" > "/tmp/bulk/file-$i.txt"
done

awslocal s3 cp /tmp/README.txt s3://artifacts/README.txt >/dev/null
awslocal s3 cp /tmp/build.json s3://artifacts/build.json >/dev/null
awslocal s3 cp /tmp/build.json s3://artifacts/2026/build.json >/dev/null
awslocal s3 cp /tmp/build.json s3://artifacts/2026/11/build.json >/dev/null
awslocal s3 cp /tmp/app.log s3://artifacts/logs/app.log >/dev/null
awslocal s3 cp /tmp/app-old.log s3://artifacts/logs/app-2026-11-28.log >/dev/null
awslocal s3 cp /tmp/large.bin s3://artifacts/large.bin >/dev/null
for file in /tmp/bulk/*.txt; do
  awslocal s3 cp "$file" "s3://artifacts/bulk/$(basename "$file")" >/dev/null
done
awslocal s3 cp /tmp/db.sql s3://backups/db-2026-11-29.sql >/dev/null

echo "s3 lab seeded (63 buckets)"
