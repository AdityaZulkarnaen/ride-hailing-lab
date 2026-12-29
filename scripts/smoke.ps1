param([string]$BaseUrl = "http://127.0.0.1:18080")

$ErrorActionPreference = "Stop"
function Invoke-LabRequest {
    param([string]$Method, [string]$Path, [hashtable]$Payload)
    $params = @{
        Method = $Method
        Uri = "$BaseUrl$Path"
        TimeoutSec = 5
    }
    if ($Payload) {
        $params.ContentType = "application/json"
        $params.Body = ConvertTo-Json -InputObject $Payload
    }
    Invoke-RestMethod @params
}

$health = Invoke-LabRequest GET "/ready"
if ($health.status -ne "ready") { throw "API is not ready" }
$driver = Invoke-LabRequest POST "/drivers" @{display_name="Jakarta Demo"; online=$true}
$pickup = @{lat=-6.1754; lon=106.8272}
$position = $pickup.Clone()
# Timestamp the synthetic observation using the API clock, even if WSL drifts.
$position.observed_at = ([DateTimeOffset]::Parse($health.server_time)).UtcDateTime.ToString("o")
Invoke-LabRequest PUT "/drivers/$($driver.id)/location" $position | Out-Null
$order = Invoke-LabRequest POST "/orders" @{
    pickup=$pickup
    destination=@{lat=-6.195; lon=106.823}
}
$path = "/orders/$($order.id)"
Write-Output "$($order.id) $($order.status)"
$limit = [DateTime]::UtcNow.AddSeconds(15)
while ($order.status -eq "REQUESTED" -and [DateTime]::UtcNow -lt $limit) {
    Start-Sleep -Milliseconds 250
    $order = Invoke-LabRequest GET $path
}
if ($order.status -ne "MATCHED") { throw "Order was not matched within 15 seconds" }
Write-Output "$($order.status) driver=$($order.driver_id) estimator=$($order.pickup_estimator)"
$action = @{driver_id=$order.driver_id}
$order = Invoke-LabRequest POST "$path/pickup" $action
if ($order.status -ne "PICKED_UP") { throw "Pickup failed" }
Write-Output $order.status
$order = Invoke-LabRequest POST "$path/complete" $action
if ($order.status -ne "COMPLETED" -or $order.version -ne 4) { throw "Completion failed" }
Write-Output "$($order.status) version=$($order.version)"
Invoke-LabRequest PATCH "/drivers/$($driver.id)" @{online=$false} | Out-Null
