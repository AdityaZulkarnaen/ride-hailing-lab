param([string]$BaseUrl = "http://127.0.0.1:18080")

$ErrorActionPreference = "Stop"
function Invoke-LabRequest {
    param([string]$Method, [string]$Path, [hashtable]$Payload, [string]$Key)
    $params = @{
        Method = $Method
        Uri = "$BaseUrl$Path"
        TimeoutSec = 5
    }
    if ($Method -ne "GET") {
        $params.Headers = @{ "X-Run-Id" = $session.run_id }
        if ($Key) { $params.Headers["Idempotency-Key"] = $Key }
    }
    if ($Payload) {
        $params.ContentType = "application/json"
        $params.Body = ConvertTo-Json -InputObject $Payload
    }
    Invoke-RestMethod @params
}

$health = Invoke-LabRequest GET "/ready"
if ($health.status -ne "ready") { throw "API is not ready" }
$session = Invoke-LabRequest GET "/simulation"
if ($session.state -eq "READY") {
    $session = Invoke-LabRequest POST "/simulation/start" @{driver_count=16; orders_per_minute=0; seed=42}
}
if ($session.state -ne "RUNNING") { throw "Resume the simulation before the smoke test." }
$pickup = @{lat=-6.1754; lon=106.8272}
$trip = @{
    pickup=$pickup
    destination=@{lat=-6.195; lon=106.823}
}
$route = Invoke-LabRequest POST "/routes" $trip
if ($route.geometry.coordinates.Count -lt 2) { throw "Missing route" }
Write-Output "$($route.estimator) $($route.distance_meters) m, $($route.duration_seconds) s"
$limit = [DateTime]::UtcNow.AddSeconds(15)
while (!(Invoke-LabRequest GET "/snapshot").pricing_ready) {
    if ([DateTime]::UtcNow -ge $limit) { throw "No fresh pricing sample" }
    Start-Sleep -Milliseconds 200
}
$quote = Invoke-LabRequest POST "/quotes" $trip
$order = Invoke-LabRequest POST "/orders" @{quote_id=$quote.quote_id}
if ($order.quote_id -ne $quote.quote_id -or $order.fare_idr -ne $quote.fare.total_idr) { throw "Fare mismatch" }
Write-Output "Locked fare IDR $($order.fare_idr)"
$path = "/orders/$($order.id)"
Write-Output "$($order.id) $($order.status)"
$limit = [DateTime]::UtcNow.AddSeconds(15)
while ($order.status -eq "REQUESTED" -and [DateTime]::UtcNow -lt $limit) {
    Start-Sleep -Milliseconds 250
    $order = Invoke-LabRequest GET $path
}
if ($order.status -ne "MATCHED") { throw "Order was not matched within 15 seconds" }
Write-Output "$($order.status) driver=$($order.driver_id) estimator=$($order.pickup_estimator)"
# Let the worker drive both legs; the script only observes the transitions.
$limit = [DateTime]::UtcNow.AddSeconds(150)
foreach ($expected in @("PICKED_UP","COMPLETED")) {
    while ($order.status -ne $expected -and [DateTime]::UtcNow -lt $limit) {
        Start-Sleep -Milliseconds 250
        $order = Invoke-LabRequest GET $path
    }
    if ($order.status -ne $expected) { throw "Expected $expected, got $($order.status)" }
    Write-Output $order.status
}
if ($order.status -ne "COMPLETED" -or $order.version -ne 4) { throw "Completion failed" }
Write-Output "$($order.status) version=$($order.version)"

# This smoke test uses payment_scenario=success.
$limit = [DateTime]::UtcNow.AddSeconds(45)
do {
    Start-Sleep -Milliseconds 500
    $payment = Invoke-LabRequest GET "$path/payment"
    $history = Invoke-LabRequest GET "$path/notifications"
} while ((!$payment -or $history.Count -lt 5) -and [DateTime]::UtcNow -lt $limit)
if ($payment.status -ne 'SUCCEEDED' -or $payment.amount_idr -ne $order.fare_idr) { throw "Expected a paid trip at the locked fare" }
$again = Invoke-LabRequest POST "/payments" @{order_id=$order.id} "sim:$($order.id):1"
if (!$again.payment_id -or $again.payment_id -ne $payment.payment_id -or $again.amount_idr -ne $order.fare_idr) {
    throw "Payment replay mismatch"
}
$types = $history.event_type -join ','
if ($types -ne 'order.requested,order.matched,order.picked_up,order.completed,payment.succeeded') {
    throw "Unexpected notification history $types"
}
Write-Output "$($payment.status) IDR $($payment.amount_idr) replay=$($again.payment_id)"
Write-Output $types
