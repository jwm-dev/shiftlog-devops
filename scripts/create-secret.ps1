$ErrorActionPreference = 'Stop'
if ((kubectl config current-context) -ne 'kind-shiftlog') { throw 'Select kind-shiftlog first' }
$bytes = New-Object byte[] 32
$rng = [Security.Cryptography.RandomNumberGenerator]::Create()
try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
$password = [BitConverter]::ToString($bytes).Replace('-', '')
@{
  apiVersion='v1'
  kind='Secret'
  metadata=@{name='redis-auth'; namespace='shiftlog'}
  stringData=@{password=$password; 'redis.conf'="requirepass $password`n"}
} | ConvertTo-Json -Depth 4 | kubectl create -f -
if ($LASTEXITCODE) { throw 'Cannot create redis-auth. Keep the existing Secret on repeat deployments.' }
