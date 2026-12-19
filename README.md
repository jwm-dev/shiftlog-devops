# Shiftlog

[![Verify and publish](https://github.com/jwm-dev/shiftlog-devops/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/jwm-dev/shiftlog-devops/actions/workflows/ci.yml)
[Technical report](REPORT.pdf) · [17 screenshots](evidence/) · [Failure demonstration](https://github.com/jwm-dev/shiftlog-devops/pull/1)

Shiftlog stores a short handoff note under an ID. Two stateless Go pods share one password-protected Redis instance. The API is for a local lab on Kind. Keep the port-forward on loopback and use sample data. The API has no user authentication or TLS.

## Start from a clean clone

These commands use **PowerShell 7.4+** on Windows x64 with Docker Desktop running Linux containers. Run each block from the repository root in the same shell unless indicated. Use a clean Docker environment with the cluster name `shiftlog` free. Internet access is needed for images, modules and the optional infrastructure provider.

| Component | Version tested | Purpose |
| --- | --- | --- |
| Git, PowerShell | 2.52.0, 7.6.9 | Clone and run the lab |
| Docker Engine | 29.0.1 | Linux container builds and Kind node |
| Kind, Kubernetes | v0.30.0, v1.34.0 | Single node with the standard local-path provisioner |
| kubectl | v1.34.1 | Deploy, inspect and forward |
| Go | 1.27.5 | Local tests only |
| Redis, Trivy, curl client | 7.4.7-alpine, 0.77.0, 8.17.0 | Pulled as containers |
| OpenTofu | 1.13.9 | Optional quota exercise |

Install [Docker Desktop](https://www.docker.com/products/docker-desktop/), [Kind](https://github.com/kubernetes-sigs/kind/releases/tag/v0.30.0), [kubectl](https://kubernetes.io/docs/tasks/tools/install-kubectl-windows/), [Go](https://go.dev/dl/) and [PowerShell](https://github.com/PowerShell/PowerShell/releases) on PATH. Rename the Kind Windows AMD64 binary to `kind.exe`. Windows includes `curl.exe`.

```powershell
git clone https://github.com/jwm-dev/shiftlog-devops.git
Set-Location shiftlog-devops
docker version
kind version
kubectl version --client
$env:KUBECONFIG = Join-Path $PWD 'shiftlog.kubeconfig'
kind create cluster --name shiftlog --image kindest/node:v1.34.0 --kubeconfig "$env:KUBECONFIG" --wait 120s
kubectl config current-context
kubectl get nodes
kubectl get storageclass
```

Expect `kind-shiftlog`, a Ready node and `standard (default)`. In a new shell return to the root and repeat the KUBECONFIG assignment. The file contains cluster credentials and is ignored by Git.

### 1. Choose one application image

Use the SHA from the [recorded main release](https://github.com/jwm-dev/shiftlog-devops/actions/runs/50442740362) on linux/amd64. The short local alias matches the manifest. For a later successful main release, replace the SHA with the full commit ID.

```powershell
$image = 'ghcr.io/jwm-dev/shiftlog-devops:ec45c0140ae9232b6e9dbadf1d955c6f42711ef7'
docker pull $image
if ($LASTEXITCODE) { throw 'Pull failed. Use the source build below.' }
docker tag $image shiftlog:1.0.0
```

For a source build, including when GHCR is inaccessible, use this alternative. The recovery screenshots used this local application build.

```powershell
docker build --provenance=false --sbom=false -t shiftlog:1.0.0 .
```

### 2. Load the image, create the Secret and deploy

```powershell
kind load docker-image shiftlog:1.0.0 --name shiftlog
if ($LASTEXITCODE) { throw 'Check Kind image import before deploying' }
kubectl apply -f k8s/namespace.yaml
./scripts/create-secret.ps1
kubectl apply -k k8s/
kubectl -n shiftlog rollout status deployment/redis --timeout=180s
kubectl -n shiftlog rollout status deployment/shiftlog --timeout=180s
kubectl -n shiftlog get pods,svc,pvc
kubectl -n shiftlog get configmap/shiftlog secret/redis-auth
```

Run the Secret script once. It generates 32 random bytes in memory and streams a password and matching Redis configuration to `kubectl create` on stdin. [The template](k8s/secret-template.yaml) shows the key names only. Never apply the template or commit populated YAML. Use `-k` for the deployment to exclude the template and optional observer. Reuse the Secret on repeat deployments. The lab has one Redis pod, two API pods, two ClusterIP Services and one Bound 1 GiB claim. Redis writes an append-only file to `/data`.

### 3. Reach the API

Leave this command running in one terminal.

```powershell
kubectl -n shiftlog port-forward svc/shiftlog 8080:80
```

Run the following in a second PowerShell window. Expect `alive`, `ready`, a save confirmation and a 200 response with the note and an `X-Replica` header. A PUT overwrites an entry. IDs accept 1–48 ASCII letters, digits, underscores or hyphens. Notes must be nonblank UTF-8 up to 1024 bytes.

```powershell
curl.exe -fsS http://127.0.0.1:8080/healthz
curl.exe -fsS http://127.0.0.1:8080/ready
curl.exe -fsS -X PUT http://127.0.0.1:8080/entries/n17 -d 'Night 17 - valve B checked'
curl.exe -si http://127.0.0.1:8080/entries/n17
```

Stop forwarding with Ctrl+C before the recovery drill. A port-forward selects one pod and can close when that pod goes away.

## Tests and local Docker check

From the repo root, use free loopback ports 16379 and 18080. This disposable Redis has no host exposure beyond loopback. The PowerShell block cleans up its own two containers. Use unique names if you already have containers with these names. The application image must exist locally from step 1.

```powershell
go version
gofmt -l app tests
go vet ./...
$env:REDIS_PASSWORD = [Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:TEST_REDIS_ADDR = '127.0.0.1:16379'
$env:TEST_REDIS_PASSWORD = $env:REDIS_PASSWORD
docker network create shiftlog-demo
docker run -d --name shiftlog-db --network shiftlog-demo -p 127.0.0.1:16379:6379 -e REDIS_PASSWORD redis:7.4.7-alpine sh -c 'exec redis-server --requirepass "$REDIS_PASSWORD"'
docker run -d --name shiftlog-api --network shiftlog-demo -p 127.0.0.1:18080:8080 -e REDIS_ADDR=shiftlog-db:6379 -e REDIS_PASSWORD shiftlog:1.0.0
curl.exe -fsS --retry 5 --retry-connrefused http://127.0.0.1:18080/ready
go test -count=1 -v ./...
docker top shiftlog-api -eo pid,uid,gid,args
curl.exe -fsS -X PUT http://127.0.0.1:18080/entries/day -d 'Pumps inspected'
curl.exe -fsS http://127.0.0.1:18080/entries/day
docker rm -fv shiftlog-api shiftlog-db
docker network rm shiftlog-demo
Remove-Item Env:REDIS_PASSWORD, Env:TEST_REDIS_ADDR, Env:TEST_REDIS_PASSWORD
```

All four tests should pass. Without `TEST_REDIS_ADDR`, only the live integration test skips. CI always supplies the address of a disposable Redis service and also enables Go's race detector. To reproduce the critical vulnerability gate locally, run the following from the root. A nonzero exit blocks release.

```powershell
docker save -o image.tar shiftlog:1.0.0
docker run --rm -v "${PWD}/image.tar:/image.tar:ro" aquasec/trivy:0.77.0 image --input /image.tar --scanners vuln --severity CRITICAL --exit-code 1 --no-progress
Remove-Item -LiteralPath image.tar
```

## Verify recovery

Use the original cluster shell after step 3. This exercise deliberately replaces one API pod and restarts Redis. Use only this disposable cluster. The observer makes 24 separate requests directly through the Service while a background job deletes one ready API pod. Each response identifies its serving replica. The script fails if any request misses HTTP 200.

```powershell
kubectl apply -f k8s/client.yaml
kubectl -n shiftlog wait --for=condition=Ready pod/observer --timeout=90s
kubectl -n shiftlog get pvc
kubectl -n shiftlog exec observer -- curl -fsS http://shiftlog/entries/n17
./scripts/availability.ps1
kubectl -n shiftlog get deploy,pods
kubectl -n shiftlog rollout restart deployment/redis
kubectl -n shiftlog rollout status deployment/redis --timeout=120s
kubectl -n shiftlog rollout status deployment/shiftlog --timeout=120s
kubectl -n shiftlog get pods,pvc
kubectl -n shiftlog exec observer -- curl -fsi http://shiftlog/entries/n17
kubectl delete -f k8s/client.yaml
```

Check for two available API replicas, a new Redis pod, the same volume name and the same note. API readiness can return 503 during the single Redis restart. The PVC does not protect against deleting the cluster.

### Troubleshooting and observations

```powershell
kubectl -n shiftlog logs -l app=shiftlog --prefix --tail=10
kubectl -n shiftlog describe pods -l app=shiftlog
kubectl -n shiftlog logs deployment/redis --tail=10
kubectl -n shiftlog get events --sort-by=.lastTimestamp
docker exec shiftlog-control-plane crictl stats
```

Kind here has no Metrics API. The last command gives per-container CPU and memory. With metrics-server installed you can also use `kubectl -n shiftlog top pods`. For ImagePullBackOff, check the node with `docker exec shiftlog-control-plane crictl images`. Load **only** the application tag as in step 2. Redis and curl pull directly. For a Pending PVC, inspect `kubectl -n shiftlog describe pvc redis-data`. The standard provisioner waits for the first consumer. If readiness stays false, check the Redis rollout, Service endpoints and Secret key names without printing values.

## Optional infrastructure as code

[OpenTofu](https://opentofu.org/) manages a ResourceQuota in [infra/main.tf](infra/main.tf). It caps the lab at ten pods, two claims and 2 GiB of requested storage, leaving space for rollouts and the observer. No cloud account is involved. After step 2, run these commands and review the plan before entering `yes`.

```powershell
$env:TF_VAR_kubeconfig = $env:KUBECONFIG
tofu -chdir=infra init
tofu -chdir=infra validate
tofu -chdir=infra plan
tofu -chdir=infra apply
kubectl -n shiftlog describe quota lab-budget
```

## Pipeline and evidence

[GitHub Actions](.github/workflows/ci.yml) runs formatting, vet, tests, build and Trivy on pull requests to main and on main pushes. The main-only publish job has package write access and pushes the scanned archive under the full Git SHA. No registry credential belongs in this repository. [The deliberately failed run](https://github.com/jwm-dev/shiftlog-devops/actions/runs/50442149449) used an incorrect HTTP 418 expectation. [The passing PR](https://github.com/jwm-dev/shiftlog-devops/actions/runs/50442493013) fixed the test and the missing command directory.

The [evidence folder](evidence/) contains numbered terminal screenshots. The commands ran in PowerShell with output displayed in xterm.js. Screens 01–04 cover local behavior, tests and packaging. Screens 05–08 use GitHub CLI, Trivy and the registry. Screens 09–13 show the cluster, configuration and original record. Screens 14–17 show recovery and diagnostics. The [two-page report](REPORT.pdf) includes the architecture and interpretation.

## Clean up

If you used OpenTofu, run `tofu -chdir=infra destroy` with the same kubeconfig environment variable and confirm removal of the quota first. Stop any port-forward. The following removes the lab node and **all its data**, including the PVC. It leaves other clusters intact.

```powershell
kind delete cluster --name shiftlog --kubeconfig "$env:KUBECONFIG"
Remove-Item -LiteralPath ./shiftlog.kubeconfig -ErrorAction SilentlyContinue
Remove-Item Env:KUBECONFIG -ErrorAction SilentlyContinue
```
