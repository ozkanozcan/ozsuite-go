#!/usr/bin/env bash
# Usage: scripts/release.sh <paket> <sürüm>   örn. scripts/release.sh netgsm v0.1.0
# Çekirdeği commit + etiket + push eder, proxy'de görünmesini bekler, adaptörü
# o sürüme bağlar, çalışma alanı olmadan (GOWORK=off) test eder, commit +
# etiket + push eder.
set -euo pipefail
p="$1"; v="$2"
root="$(cd "$(dirname "$0")/.." && pwd)"
mod="github.com/ozkanozcan/ozsuite-go"
cd "$root"

check() { (cd "$1" && test -z "$(gofmt -l .)" && go vet ./... && go test -count=1 ./...); }

# 1. Çekirdek
if git rev-parse -q --verify "refs/tags/$p/$v" >/dev/null; then
  echo "çekirdek etiketi zaten var, adaptörden devam"
  git push -q origin HEAD:main "refs/tags/$p/$v"
else
  check "$p"
  git add "$p"
  git diff --cached --quiet || git commit -q -m "$p: $v"
  git tag -a "$p/$v" -m "$p $v"
  git push -q origin HEAD:main "refs/tags/$p/$v"
fi

# 2. Çekirdek sürümü çözülebilene kadar bekle (proxy, olmazsa direct)
for i in $(seq 1 60); do
  if GOWORK=off go list -m "$mod/$p@$v" >/dev/null 2>&1; then break; fi
  sleep 20
done
GOWORK=off go list -m "$mod/$p@$v"
GOPROXY=https://proxy.golang.org GOWORK=off go list -m "$mod/$p@$v" >/dev/null 2>&1 || echo "çekirdek proxy'de henüz yok (direct ile devam)"

# 3. Adaptörü yayınlanan çekirdeğe bağla ve çalışma alanı olmadan doğrula
a="laravelgo/$p"
(cd "$a" && go mod edit -require="$mod/$p@$v" \
  && GOWORK=off go mod tidy \
  && GOWORK=off go vet ./... && GOWORK=off go test -count=1 ./...)
check "$a"
git add "$a"
git commit -q -m "laravelgo/$p: $v"
git tag -a "laravelgo/$p/$v" -m "laravelgo/$p $v"
git push -q origin HEAD:main "refs/tags/laravelgo/$p/$v"
GOPROXY=https://proxy.golang.org GOWORK=off go list -m "$mod/laravelgo/$p@$v" || echo "adaptör proxy'de henüz yok (sonra tekrar dene)"
echo "yayınlandı: $p/$v ve laravelgo/$p/$v"
