param(
    [string]$SourceUrl = "https://download.geofabrik.de/asia/indonesia/java/java-latest.osm.pbf",
    [string]$SourceFile,
    [string]$Area = "106.65,-6.41,106.99,-6.05",
    [string]$WorkDir = "$PSScriptRoot/../../data/osrm",
    [string]$Image = "ghcr.io/project-osrm/osrm-backend:v5.27.1",
    [string]$Osmium = "iboates/osmium@sha256:b051860d7c60841f9cea53a7a2dc61340f042900f0632d5ab9aca78641e16089"
)

$ErrorActionPreference = "Stop"
function Invoke-MapTool {
    & docker @args
    if ($LASTEXITCODE) { throw "Map tool failed ($LASTEXITCODE). See the output above." }
}

$work = (New-Item -ItemType Directory -Path $WorkDir -Force).FullName
if (!$SourceFile) {
    $SourceFile = Join-Path $work "java.osm.pbf"
    if (!(Test-Path -LiteralPath $SourceFile)) {
        $download = "$SourceFile.part"
        curl.exe -fsSL --retry 3 -C - -o $download $SourceUrl
        if ($LASTEXITCODE) { throw "PBF download failed" }
        Move-Item -LiteralPath $download -Destination $SourceFile
    }
}
$source = Get-Item -LiteralPath $SourceFile
$version = "build-" + [guid]::NewGuid().ToString("N")
$folder = New-Item -ItemType Directory -Path (Join-Path $work $version)
$mount = "$($folder.FullName):/data"
$hash = (Get-FileHash -LiteralPath $source.FullName -Algorithm SHA256).Hash
Write-Output "OSM source $($source.Name) SHA256 $hash"
Invoke-MapTool run --rm -v "$($source.DirectoryName):/source:ro" -v $mount --entrypoint osmium $Osmium extract -b $Area -s complete_ways "/source/$($source.Name)" -o /data/jakarta.osm.pbf
Invoke-MapTool run --rm -v $mount $Image osrm-extract -t 2 -p /opt/car.lua /data/jakarta.osm.pbf
Invoke-MapTool run --rm -v $mount $Image osrm-partition -t 2 /data/jakarta.osrm
Invoke-MapTool run --rm -v $mount $Image osrm-customize -t 2 /data/jakarta.osrm

# Publish a version only after both real OSRM endpoints have passed.
$container = Invoke-MapTool run -d --rm -v "${mount}:ro" -p 127.0.0.1::5000 $Image osrm-routed -t 2 --algorithm mld /data/jakarta.osrm
try {
    $address = Invoke-MapTool port $container 5000/tcp
    $base = "http://$address"
    $route = $null
    for ($i=0; $i -lt 60; $i++) {
        try {
            $route = Invoke-RestMethod "$base/route/v1/driving/106.8272,-6.1754;106.823,-6.195?geometries=geojson" -TimeoutSec 3
            break
        } catch { Start-Sleep -Seconds 1 }
    }
    if ($route.code -ne "Ok" -or $route.routes[0].distance -le 0) { throw "Route failed" }
    $table = Invoke-RestMethod "$base/table/v1/driving/106.8272,-6.1754;106.83,-6.185;106.823,-6.195?sources=0;1&destinations=2" -TimeoutSec 10
    if ($table.code -ne "Ok" -or $table.durations.Count -ne 2 -or $null -eq $table.durations[0][0] -or $null -eq $table.durations[1][0]) { throw "Table failed" }
    Write-Output "Route $($route.routes[0].distance) m. Table $($table.durations[0][0]) / $($table.durations[1][0]) s."
} finally {
    docker stop $container | Out-Null
}
@{source=$source.Name;sha256=$hash;area=$Area;image=$Image;created_at=[DateTime]::UtcNow.ToString("o")} |
    ConvertTo-Json | Set-Content -Encoding UTF8 -LiteralPath (Join-Path $folder.FullName "dataset.json")
# Use a small Compose env file so previous working builds remain recoverable.
@("OSRM_DATA=$version","OSRM_IMAGE=$Image") | Set-Content -Encoding ASCII -LiteralPath (Join-Path $work "active.env")
Write-Output "Dataset ready in $($folder.FullName)"
