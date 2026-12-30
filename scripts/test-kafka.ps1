# Only the isolated ride-hailing-events project is stopped during this test.
$ErrorActionPreference = "Stop"
$base = "http://127.0.0.1:18084"
$env:API_PORT = '18084'
$binding = docker compose -p ride-hailing-events port api 8080
if ($LASTEXITCODE -or $binding -ne '127.0.0.1:18084') { throw "Start the isolated ride-hailing-events stack first." }
$run = Invoke-RestMethod "$base/simulation"
$headers = @{"X-Run-Id"=$run.run_id}
function Send-LabAction($path, $payload) {
    Invoke-RestMethod -Method Post "$base/$path" -Headers $headers -ContentType application/json -Body (ConvertTo-Json $payload)
}
if ($run.state -eq 'READY') {
    $run = Send-LabAction 'simulation/start' @{driver_count=1; orders_per_minute=0; seed=42}
}
if ($run.state -ne 'RUNNING' -or $run.orders_per_minute -ne 0 -or $run.driver_count -ne 1) {
    throw "Expected a dedicated session with one driver and zero automatic orders."
}
function Wait-LabDelivery($id) {
    $deadline = [DateTime]::UtcNow.AddSeconds(90)
    do {
        $stats = Invoke-RestMethod "$base/events/status"
        $notes = Invoke-RestMethod "$base/orders/$id/notifications"
        if ($stats.pending -eq 0 -and $notes.Count -eq 2) { break }
        Start-Sleep -Milliseconds 500
    } while ([DateTime]::UtcNow -lt $deadline)
    if ($stats.pending -ne 0 -or $notes.Count -ne 2 -or $notes[0].event_type -ne 'order.requested' -or $notes[1].event_type -ne 'order.cancelled') {
        throw "Delivery failed for $id"
    }
    Write-Output "pending=$($stats.pending) retries=$($stats.retries) notifications=$($notes.Count)"
}
function New-LabCancellation {
    # The pickup is outside the matching radius of the central Jakarta fleet.
    $q = Send-LabAction 'quotes' @{pickup=@{lat=-6.1754;lon=106.94};destination=@{lat=-6.195;lon=106.823}}
    $o = Send-LabAction 'orders' @{quote_id=$q.quote_id}
    $cancelled = Send-LabAction "orders/$($o.id)/cancel" @{reason='broker drill'}
    if ($cancelled.status -ne 'CANCELLED') { throw "Cancellation failed" }
    return $o.id
}
$limit = [DateTime]::UtcNow.AddSeconds(20)
while (!(Invoke-RestMethod "$base/snapshot").pricing_ready) {
    if ([DateTime]::UtcNow -ge $limit) { throw "Pricing is not ready" }
    Start-Sleep -Milliseconds 250
}
# Verify the broker and both services work before inducing the failure.
Wait-LabDelivery (New-LabCancellation)
$before = Invoke-RestMethod "$base/events/status"
try {
    docker compose -p ride-hailing-events stop kafka
    if ($LASTEXITCODE) { throw "Could not stop isolated broker" }
    $id = New-LabCancellation
    $limit = [DateTime]::UtcNow.AddSeconds(30)
    do {
        Start-Sleep -Milliseconds 500
        $stats = Invoke-RestMethod "$base/events/status"
    } while ($stats.retries -le $before.retries -and [DateTime]::UtcNow -lt $limit)
    if ($stats.pending -ne 2 -or $stats.retries -le $before.retries) { throw "Expected two pending events and a retry" }
    Write-Output "offline pending=$($stats.pending) retries=$($stats.retries) oldest=$($stats.oldest_seconds)"
} finally {
    docker compose -p ride-hailing-events start kafka
    if ($LASTEXITCODE) { throw "Failed to restart isolated broker" }
}
Wait-LabDelivery $id
docker compose -p ride-hailing-events restart worker
if ($LASTEXITCODE) { throw "Could not restart the isolated worker" }
Wait-LabDelivery (New-LabCancellation)
Wait-LabDelivery $id
