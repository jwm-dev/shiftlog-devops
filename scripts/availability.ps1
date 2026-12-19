# Run against the disposable lab only, after writing entry n17.
$ErrorActionPreference = 'Stop'
if ((kubectl config current-context) -ne 'kind-shiftlog') { throw 'Select kind-shiftlog first' }
$before = (kubectl -n shiftlog get pods -l app=shiftlog -o json | ConvertFrom-Json).items
$ready = @($before | Where-Object { $_.status.containerStatuses[0].ready -and !$_.metadata.deletionTimestamp })
if ($ready.Count -lt 2) { throw 'Need two ready replicas' }
$victim = $ready[0].metadata.name
kubectl -n shiftlog get pods -l app=shiftlog
$job = Start-Job -ArgumentList $victim -ScriptBlock {
    param($pod)
    Start-Sleep -Seconds 2
    Get-Date -Format "HH:mm:ss 'UTC - deleting replica'" -AsUTC
    kubectl --context kind-shiftlog -n shiftlog delete pod $pod --wait=false
    if ($LASTEXITCODE) { throw 'Pod deletion failed' }
    Start-Sleep -Seconds 2
    kubectl --context kind-shiftlog -n shiftlog get pods -l app=shiftlog
}
# New TCP connection per sample. Do not retry errors or pin a port-forward to a pod.
$probe = @'
i=0
while [ "$i" -lt 24 ]; do
  date -u +%H:%M:%S | tr '\n' ' '
  curl -sS --max-time 2 -o /dev/null -w '%{http_code} %header{x-replica}\n' http://shiftlog/entries/n17
  sleep 0.5
  i=$((i+1))
done
'@
'UTC       HTTP   X-Replica   (GET http://shiftlog/entries/n17)'
kubectl -n shiftlog exec observer -- sh -c ($probe -replace "`r","") | Tee-Object -Variable results | ForEach-Object { Write-Host $_ }
Receive-Job $job -Wait -AutoRemoveJob
$ok = @($results | Where-Object { $_ -match '^\d\d:\d\d:\d\d 200 shiftlog-' }).Count
"$ok/24 successful requests"
if ($ok -ne 24) { throw 'Availability check failed' }
kubectl -n shiftlog wait --for=delete pod/$victim --timeout=45s
kubectl -n shiftlog rollout status deployment/shiftlog --timeout=90s
if ($LASTEXITCODE) { throw 'Deployment did not recover' }
