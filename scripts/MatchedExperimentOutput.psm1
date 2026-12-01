function Get-ExpectedPolicyConfiguration {
    param([double] $Weight)

    if ($Weight -eq -1) {
        return [ordered]@{
            controller = "Custom Reactive Baseline (last value)"
            feedback_weight = $null
        }
    }
    if ($Weight -eq 0) {
        return [ordered]@{
            controller = "Adaptive Window"
            feedback_weight = [double]0
        }
    }
    return [ordered]@{
        controller = "Adaptive Hybrid"
        feedback_weight = $Weight
    }
}

function Get-ExpectedRunOrder {
    param(
        [double[]] $FeedbackWeights,
        [int] $Repetitions,
        [int] $RunOrderSeed
    )

    $expected = @()
    for ($repetition = 1; $repetition -le $Repetitions; $repetition++) {
        $orderedWeights = @($FeedbackWeights)
        $orderSeed = $RunOrderSeed + $repetition - 1
        $random = [System.Random]::new($orderSeed)
        for ($i = $orderedWeights.Count - 1; $i -gt 0; $i--) {
            $j = $random.Next($i + 1)
            $swap = $orderedWeights[$i]
            $orderedWeights[$i] = $orderedWeights[$j]
            $orderedWeights[$j] = $swap
        }
        for ($runIndex = 0; $runIndex -lt $orderedWeights.Count; $runIndex++) {
            $expected += [pscustomobject]@{
                repetition = $repetition
                run_order_index = $runIndex
                run_order_seed = $orderSeed
                weight = $orderedWeights[$runIndex]
            }
        }
    }
    return $expected
}

function Assert-MatchedResumeArtifacts {
    param(
        [string] $OutputDirectory,
        [object] $Summary,
        [object] $Metadata
    )

    if ($Summary.artifact_integrity -ne "verified" -or @($Summary.artifact_errors).Count -ne 0) {
        throw "Run summary reports incomplete artifact integrity."
    }
    $runId = [string]$Summary.run_id
    $requiredDataArtifacts = @(
        "$runId-manifest.json",
        "$runId-scaler.jsonl",
        "$runId-loadgen.jsonl"
    )
    $integrityName = "$runId-integrity.json"
    $requiredSummaryArtifacts = @($requiredDataArtifacts + "$runId-run.json" + $integrityName)

    foreach ($artifactName in @($Summary.artifacts)) {
        if ([IO.Path]::GetFileName([string]$artifactName) -ne [string]$artifactName) {
            throw "Summary contains an unsafe artifact path."
        }
        if (-not (Test-Path -LiteralPath (Join-Path $OutputDirectory $artifactName) -PathType Leaf)) {
            throw "Summary artifact is missing: $artifactName"
        }
    }
    foreach ($artifactName in $requiredSummaryArtifacts) {
        if (@($Summary.artifacts | Where-Object { $_ -eq $artifactName }).Count -ne 1) {
            throw "Summary does not reference required artifact $artifactName exactly once."
        }
    }

    foreach ($artifactName in @($Metadata.artifacts)) {
        if ([IO.Path]::GetFileName([string]$artifactName) -ne [string]$artifactName) {
            throw "Run metadata contains an unsafe artifact path."
        }
        if (-not (Test-Path -LiteralPath (Join-Path $OutputDirectory $artifactName) -PathType Leaf)) {
            throw "Run metadata artifact is missing: $artifactName"
        }
    }
    foreach ($artifactName in @($requiredDataArtifacts + "$runId-summary.json" + $integrityName)) {
        if (@($Metadata.artifacts | Where-Object { $_ -eq $artifactName }).Count -ne 1) {
            throw "Run metadata does not reference required artifact $artifactName exactly once."
        }
    }

    foreach ($artifactName in $requiredDataArtifacts) {
        $expectedHash = $Summary.artifact_sha256.PSObject.Properties[$artifactName]
        if (-not $expectedHash -or [string]$expectedHash.Value -notmatch '^[0-9a-fA-F]{64}$') {
            throw "Run summary has no valid SHA-256 for $artifactName."
        }
        $actualHash = (Get-FileHash -LiteralPath (Join-Path $OutputDirectory $artifactName) -Algorithm SHA256).Hash
        if (-not [string]::Equals($actualHash, [string]$expectedHash.Value, [StringComparison]::OrdinalIgnoreCase)) {
            throw "SHA-256 mismatch for $artifactName."
        }
    }

    $integrityPath = Join-Path $OutputDirectory $integrityName
    $integrity = Get-Content -LiteralPath $integrityPath -Raw | ConvertFrom-Json
    if ($integrity.schema_version -ne 1 -or $integrity.run_id -ne $runId) {
        throw "Run integrity manifest schema or run_id is invalid."
    }
    $integrityArtifactNames = @(@($Metadata.artifacts | Where-Object { $_ -ne $integrityName }) + "$runId-run.json")
    foreach ($artifactName in $integrityArtifactNames) {
        if ([IO.Path]::GetFileName([string]$artifactName) -ne [string]$artifactName) {
            throw "Run integrity manifest contains an unsafe artifact path."
        }
        $expectedHash = $integrity.artifact_sha256.PSObject.Properties[$artifactName]
        if (-not $expectedHash -or [string]$expectedHash.Value -notmatch '^[0-9a-fA-F]{64}$') {
            throw "Run integrity manifest has no valid SHA-256 for $artifactName."
        }
        $actualHash = (Get-FileHash -LiteralPath (Join-Path $OutputDirectory $artifactName) -Algorithm SHA256).Hash
        if (-not [string]::Equals($actualHash, [string]$expectedHash.Value, [StringComparison]::OrdinalIgnoreCase)) {
            throw "Run integrity SHA-256 mismatch for $artifactName."
        }
    }

    $manifestPath = Join-Path $OutputDirectory "$runId-manifest.json"
    $manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
    if ($manifest.run_id -ne $runId -or $manifest.status -ne $Summary.manifest_status) {
        throw "Manifest run_id or status does not match the run summary."
    }

    $scalerRecords = @(
        foreach ($line in Get-Content -LiteralPath (Join-Path $OutputDirectory "$runId-scaler.jsonl")) {
            if (-not $line.Trim()) { continue }
            $record = $line | ConvertFrom-Json
            if ($record.run_id -ne $runId) {
                throw "Scaler record run_id does not match the run summary."
            }
            $record
        }
    )
    $snapshotRecords = @($scalerRecords | Where-Object { $_.record_type -eq "snapshot" })
    $completeSnapshotCount = @($snapshotRecords | Where-Object { $_.payload.window_complete }).Count
    if (
        $snapshotRecords.Count -eq 0 -or
        $snapshotRecords.Count -ne [int]$Summary.snapshot_count -or
        $completeSnapshotCount -ne [int]$Summary.complete_snapshot_count -or
        ($snapshotRecords.Count - $completeSnapshotCount) -ne [int]$Summary.incomplete_snapshot_count
    ) {
        throw "Scaler JSONL snapshot counts do not match the run summary."
    }

    $loadgenRecords = @(
        foreach ($line in Get-Content -LiteralPath (Join-Path $OutputDirectory "$runId-loadgen.jsonl")) {
            if (-not $line.Trim()) { continue }
            $record = $line | ConvertFrom-Json
            if ($record.run_id -ne $runId) {
                throw "Load-generator record run_id does not match the run summary."
            }
            $record
        }
    )
    if ($loadgenRecords.Count -eq 0 -or $loadgenRecords.Count -ne [int]$Summary.load_generator_steps) {
        throw "Load-generator JSONL record count does not match the run summary."
    }
}

function New-MatchedExperimentOutputDirectory {
    param([string] $Path)

    New-Item -ItemType Directory -Path $Path -ErrorAction Stop | Out-Null
}

function Initialize-MatchedExperimentOutputDirectory {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)]
        [string] $OutputDirectory,
        [switch] $Resume,
        [int] $SkipRuns = 0,
        [double[]] $FeedbackWeights = @(),
        [int] $Repetitions = 1,
        [int] $RunOrderSeed = 0
    )

    $resolvedOutputDirectory = [IO.Path]::GetFullPath($OutputDirectory)
    $outputExists = Test-Path -LiteralPath $resolvedOutputDirectory

    if (-not $Resume) {
        if ($SkipRuns -ne 0) {
            throw "SkipRuns requires -Resume and an existing, validated output directory."
        }
        if ($outputExists) {
            throw "Output directory already exists; refusing to modify it: $resolvedOutputDirectory"
        }
        New-MatchedExperimentOutputDirectory -Path $resolvedOutputDirectory
        return [pscustomobject]@{
            OutputDirectory = $resolvedOutputDirectory
            PreexistingRunOutcomes = @()
        }
    }

    if ($SkipRuns -le 0) {
        throw "-Resume requires SkipRuns to be greater than zero."
    }
    if (-not $outputExists -or -not (Test-Path -LiteralPath $resolvedOutputDirectory -PathType Container)) {
        throw "-Resume requires an existing output directory: $resolvedOutputDirectory"
    }
    if (Test-Path -LiteralPath (Join-Path $resolvedOutputDirectory "campaign-summary.json")) {
        throw "Cannot resume because campaign-summary.json already exists; refusing to overwrite it."
    }

    $plannedRuns = Get-ExpectedRunOrder -FeedbackWeights $FeedbackWeights -Repetitions $Repetitions -RunOrderSeed $RunOrderSeed
    if ($SkipRuns -gt $plannedRuns.Count) {
        throw "SkipRuns cannot exceed the total planned runs."
    }
    $summaryFiles = @(
        Get-ChildItem -LiteralPath $resolvedOutputDirectory -Filter "*-summary.json" -File |
            Where-Object { $_.Name -ne "campaign-summary.json" }
    )
    if ($summaryFiles.Count -ne $SkipRuns) {
        throw "SkipRuns=$SkipRuns requires exactly that many existing per-run summaries in $resolvedOutputDirectory; found $($summaryFiles.Count)."
    }

    $summaryByPosition = @{}
    foreach ($summaryFile in $summaryFiles) {
        try {
            $summaryData = Get-Content -LiteralPath $summaryFile.FullName -Raw | ConvertFrom-Json
            if (-not $summaryData.run_id -or $summaryFile.Name -ne "$($summaryData.run_id)-summary.json") {
                throw "Summary filename and run_id do not match."
            }
            $metadataPath = Join-Path $resolvedOutputDirectory "$($summaryData.run_id)-run.json"
            if (-not (Test-Path -LiteralPath $metadataPath -PathType Leaf)) {
                throw "Required run metadata is missing."
            }
            $runMetadata = Get-Content -LiteralPath $metadataPath -Raw | ConvertFrom-Json
            if ($runMetadata.run_id -ne $summaryData.run_id) {
                throw "Summary and run metadata IDs do not match."
            }
            Assert-MatchedResumeArtifacts `
                -OutputDirectory $resolvedOutputDirectory `
                -Summary $summaryData `
                -Metadata $runMetadata
            $position = [int]$runMetadata.repetition
            $position = (($position - 1) * $FeedbackWeights.Count) + [int]$runMetadata.run_order_index
            if ($position -lt 0 -or $position -ge $SkipRuns -or $summaryByPosition.ContainsKey($position)) {
                throw "Existing run metadata does not form the expected completed prefix."
            }

            $expected = $plannedRuns[$position]
            $configuration = Get-ExpectedPolicyConfiguration -Weight $expected.weight
            if (
                [int]$runMetadata.repetition -ne $expected.repetition -or
                [int]$runMetadata.run_order_index -ne $expected.run_order_index -or
                [int]$runMetadata.run_order_seed -ne $expected.run_order_seed -or
                $runMetadata.controller -ne $configuration.controller -or
                $runMetadata.feedback_weight -ne $configuration.feedback_weight
            ) {
                throw "Existing run metadata does not match the requested campaign order and policy configuration."
            }
            $summaryByPosition[$position] = [pscustomobject]@{
                Summary = $summaryData
                Metadata = $runMetadata
            }
        }
        catch {
            throw "Cannot resume from '$($summaryFile.Name)': $($_.Exception.Message)"
        }
    }
    for ($position = 0; $position -lt $SkipRuns; $position++) {
        if (-not $summaryByPosition.ContainsKey($position)) {
            throw "Cannot resume: run position $position is missing from the existing summaries."
        }
    }

    $preexistingRunOutcomes = @(
        for ($position = 0; $position -lt $SkipRuns; $position++) {
            $summaryData = $summaryByPosition[$position].Summary
            $runMetadata = $summaryByPosition[$position].Metadata
            [ordered]@{
                run_id = $summaryData.run_id
                repetition = $runMetadata.repetition
                controller = $runMetadata.controller
                feedback_weight = $runMetadata.feedback_weight
                status = $runMetadata.status
                eligible_for_comparison = $summaryData.eligible_for_comparison
                expected_measurement_snapshot_count = $summaryData.expected_measurement_snapshot_count
                observed_snapshot_count = $summaryData.snapshot_count
                complete_snapshot_count = $summaryData.complete_snapshot_count
                complete_fraction_of_expected = $summaryData.complete_snapshot_fraction
                manifest_status = $summaryData.manifest_status
                artifact_errors = @($summaryData.artifact_errors)
                rejection_reason = if (-not $summaryData.eligible_for_comparison) {
                    "Existing run is ineligible: manifest_status=$($summaryData.manifest_status), complete_fraction_of_expected=$($summaryData.complete_snapshot_fraction), artifact_errors=$(@($summaryData.artifact_errors) -join '; ')."
                } else {
                    $null
                }
            }
        }
    )

    return [pscustomobject]@{
        OutputDirectory = $resolvedOutputDirectory
        PreexistingRunOutcomes = $preexistingRunOutcomes
    }
}

function Write-MatchedExperimentCampaignSummary {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)]
        [string] $Path,
        [Parameter(Mandatory)]
        [object] $Summary
    )

    $summaryBytes = [Text.UTF8Encoding]::new($false).GetBytes(
        ($Summary | ConvertTo-Json -Depth 20)
    )
    $summaryStream = [IO.File]::Open(
        $Path,
        [IO.FileMode]::CreateNew,
        [IO.FileAccess]::Write,
        [IO.FileShare]::None
    )
    try {
        $summaryStream.Write($summaryBytes, 0, $summaryBytes.Length)
    }
    finally {
        $summaryStream.Dispose()
    }
}

function Write-MatchedExperimentIntegrityManifest {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)]
        [string] $OutputDirectory,
        [Parameter(Mandatory)]
        [string] $RunId,
        [Parameter(Mandatory)]
        [string[]] $ArtifactNames
    )

    $hashes = [ordered]@{}
    foreach ($artifactName in $ArtifactNames) {
        if ([IO.Path]::GetFileName($artifactName) -ne $artifactName) {
            throw "Refusing to hash an unsafe run artifact path: $artifactName"
        }
        $artifactPath = Join-Path $OutputDirectory $artifactName
        if (-not (Test-Path -LiteralPath $artifactPath -PathType Leaf)) {
            throw "Cannot create run integrity manifest; artifact is missing: $artifactName"
        }
        $hashes[$artifactName] = (Get-FileHash -LiteralPath $artifactPath -Algorithm SHA256).Hash.ToLowerInvariant()
    }
    $integrityManifest = [ordered]@{
        schema_version = 1
        run_id = $RunId
        artifact_sha256 = $hashes
    }
    $integrityBytes = [Text.UTF8Encoding]::new($false).GetBytes(
        ($integrityManifest | ConvertTo-Json -Depth 10)
    )
    $integrityStream = [IO.File]::Open(
        (Join-Path $OutputDirectory "$RunId-integrity.json"),
        [IO.FileMode]::CreateNew,
        [IO.FileAccess]::Write,
        [IO.FileShare]::None
    )
    try {
        $integrityStream.Write($integrityBytes, 0, $integrityBytes.Length)
    }
    finally {
        $integrityStream.Dispose()
    }
}

Export-ModuleMember -Function Initialize-MatchedExperimentOutputDirectory, Write-MatchedExperimentCampaignSummary, Write-MatchedExperimentIntegrityManifest
