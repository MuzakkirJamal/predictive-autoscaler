$modulePath = Join-Path $PSScriptRoot "..\MatchedExperimentOutput.psm1"
Import-Module $modulePath -Force

function Assert-ThrowsWithMessage {
    param(
        [scriptblock] $Command,
        [string] $MessagePattern
    )

    $caughtException = $null
    try {
        & $Command
    }
    catch {
        $caughtException = $_.Exception
    }
    if (-not $caughtException) {
        throw "Expected the command to throw."
    }
    if ($caughtException.Message -notlike $MessagePattern) {
        throw "Expected error matching '$MessagePattern', got '$($caughtException.Message)'."
    }
}

function New-ValidResumeRun {
    param(
        [string] $OutputDirectory,
        [double[]] $Weights,
        [int] $Seed
    )

    $random = [System.Random]::new($Seed)
    $orderedWeights = @($Weights)
    for ($i = $orderedWeights.Count - 1; $i -gt 0; $i--) {
        $j = $random.Next($i + 1)
        $swap = $orderedWeights[$i]
        $orderedWeights[$i] = $orderedWeights[$j]
        $orderedWeights[$j] = $swap
    }
    $weight = $orderedWeights[0]
    $controller = if ($weight -eq 0) { "Adaptive Window" } else { "Adaptive Hybrid" }
    $runId = [guid]::NewGuid().ToString()
    $manifestName = "$runId-manifest.json"
    $scalerName = "$runId-scaler.jsonl"
    $loadgenName = "$runId-loadgen.jsonl"
    $summaryName = "$runId-summary.json"
    $metadataName = "$runId-run.json"

    [pscustomobject]@{ run_id = $runId; status = "completed" } |
        ConvertTo-Json | Set-Content -LiteralPath (Join-Path $OutputDirectory $manifestName)
    [pscustomobject]@{
        run_id = $runId
        record_type = "snapshot"
        payload = @{ window_complete = $true }
    } | ConvertTo-Json -Compress | Set-Content -LiteralPath (Join-Path $OutputDirectory $scalerName)
    [pscustomobject]@{ run_id = $runId; step = 1 } |
        ConvertTo-Json -Compress | Set-Content -LiteralPath (Join-Path $OutputDirectory $loadgenName)

    $hashes = [ordered]@{}
    foreach ($name in @($manifestName, $scalerName, $loadgenName)) {
        $hashes[$name] = (Get-FileHash -LiteralPath (Join-Path $OutputDirectory $name) -Algorithm SHA256).Hash.ToLowerInvariant()
    }
    [pscustomobject]@{
        schema_version = 1
        run_id = $runId
        artifact_integrity = "verified"
        artifact_errors = @()
        artifact_sha256 = $hashes
        artifacts = @($manifestName, $scalerName, $loadgenName, $metadataName, "$runId-integrity.json")
        manifest_status = "completed"
        snapshot_count = 1
        complete_snapshot_count = 1
        incomplete_snapshot_count = 0
        load_generator_steps = 1
        eligible_for_comparison = $true
        expected_measurement_snapshot_count = 1
        complete_snapshot_fraction = 1.0
    } | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath (Join-Path $OutputDirectory $summaryName)
    [pscustomobject]@{
        run_id = $runId
        repetition = 1
        run_order_index = 0
        run_order_seed = $Seed
        controller = $controller
        feedback_weight = $weight
        status = "completed"
        artifacts = @($manifestName, $scalerName, $loadgenName, $summaryName, "$runId-integrity.json")
    } | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath (Join-Path $OutputDirectory $metadataName)
    Write-MatchedExperimentIntegrityManifest `
        -OutputDirectory $OutputDirectory `
        -RunId $runId `
        -ArtifactNames @($manifestName, $scalerName, $loadgenName, $summaryName, $metadataName)

    return $runId
}

Describe "Initialize-MatchedExperimentOutputDirectory" {
    BeforeEach {
        $testRoot = Join-Path ([IO.Path]::GetTempPath()) ("matched-output-test-" + [guid]::NewGuid().ToString("N"))
        New-Item -ItemType Directory -Path $testRoot | Out-Null
        $script:testRoot = $testRoot
    }

    AfterEach {
        Remove-Item -LiteralPath $script:testRoot -Recurse -Force
    }

    It "creates a new output directory when the path does not exist" {
        $output = Join-Path $testRoot "new-output"
        $result = Initialize-MatchedExperimentOutputDirectory -OutputDirectory $output

        (Test-Path -LiteralPath $result.OutputDirectory -PathType Container) | Should Be $true
        @($result.PreexistingRunOutcomes).Count | Should Be 0
    }

    It "rejects an existing empty directory without changing it" {
        $output = Join-Path $testRoot "empty-output"
        New-Item -ItemType Directory -Path $output | Out-Null

        Assert-ThrowsWithMessage { Initialize-MatchedExperimentOutputDirectory -OutputDirectory $output } "*already exists*"
        @(Get-ChildItem -LiteralPath $output -Force).Count | Should Be 0
    }

    It "rejects an existing directory containing unrelated files without changing them" {
        $output = Join-Path $testRoot "unrelated-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        $unrelated = Join-Path $output "notes.txt"
        Set-Content -LiteralPath $unrelated -Value "preserve me"

        Assert-ThrowsWithMessage { Initialize-MatchedExperimentOutputDirectory -OutputDirectory $output } "*already exists*"
        (Get-Content -LiteralPath $unrelated -Raw).Trim() | Should Be "preserve me"
    }

    It "rejects a directory created after validation but before exclusive creation" {
        InModuleScope MatchedExperimentOutput {
            $output = Join-Path ([IO.Path]::GetTempPath()) ("matched-output-race-" + [guid]::NewGuid().ToString("N"))
            if (Test-Path -LiteralPath $output) {
                throw "Race-test output path unexpectedly exists before validation."
            }
            New-Item -ItemType Directory -Path $output | Out-Null
            $unrelated = Join-Path $output "created-by-racer.txt"
            Set-Content -LiteralPath $unrelated -Value "preserve race winner"

            $caughtException = $null
            try {
                New-MatchedExperimentOutputDirectory -Path $output
            }
            catch {
                $caughtException = $_.Exception
            }
            if (-not $caughtException -or -not (Test-Path -LiteralPath $unrelated -PathType Leaf)) {
                throw "Exclusive creation did not preserve the path created after validation."
            }
            if ((Get-Content -LiteralPath $unrelated -Raw).Trim() -ne "preserve race winner") {
                throw "The file created by the race winner was modified."
            }
            Remove-Item -LiteralPath $output -Recurse -Force
        }
    }

    It "rejects existing per-run and campaign summaries without modifying them" {
        $output = Join-Path $testRoot "summary-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        $campaignSummary = Join-Path $output "campaign-summary.json"
        $runSummary = Join-Path $output "run-1-summary.json"
        Set-Content -LiteralPath $campaignSummary -Value '{"runs":[]}'
        Set-Content -LiteralPath $runSummary -Value '{"run_id":"run-1"}'
        $campaignBefore = (Get-FileHash -LiteralPath $campaignSummary -Algorithm SHA256).Hash
        $runBefore = (Get-FileHash -LiteralPath $runSummary -Algorithm SHA256).Hash

        Assert-ThrowsWithMessage { Initialize-MatchedExperimentOutputDirectory -OutputDirectory $output } "*already exists*"
        (Get-FileHash -LiteralPath $campaignSummary -Algorithm SHA256).Hash | Should Be $campaignBefore
        (Get-FileHash -LiteralPath $runSummary -Algorithm SHA256).Hash | Should Be $runBefore
    }

    It "requires explicit resume mode for SkipRuns and validates an interrupted prefix" {
        $output = Join-Path $testRoot "resume-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        Assert-ThrowsWithMessage {
            Initialize-MatchedExperimentOutputDirectory -OutputDirectory $output -SkipRuns 1
        } "*requires -Resume*"

        $weights = [double[]]@(0, 0.3)
        $seed = 991
        New-ValidResumeRun -OutputDirectory $output -Weights $weights -Seed $seed | Out-Null

        $result = Initialize-MatchedExperimentOutputDirectory `
            -OutputDirectory $output `
            -Resume `
            -SkipRuns 1 `
            -FeedbackWeights $weights `
            -Repetitions 1 `
            -RunOrderSeed $seed
        @($result.PreexistingRunOutcomes).Count | Should Be 1
        (Test-Path -LiteralPath (Join-Path $output "campaign-summary.json")) | Should Be $false
    }

    It "rejects resume when a referenced raw artifact is missing" {
        $output = Join-Path $testRoot "missing-artifact-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        $weights = [double[]]@(0)
        $runId = New-ValidResumeRun -OutputDirectory $output -Weights $weights -Seed 993
        Remove-Item -LiteralPath (Join-Path $output "$runId-scaler.jsonl")

        Assert-ThrowsWithMessage {
            Initialize-MatchedExperimentOutputDirectory `
                -OutputDirectory $output -Resume -SkipRuns 1 -FeedbackWeights $weights -Repetitions 1 -RunOrderSeed 993
        } "*artifact is missing*"
    }

    It "rejects resume when a raw artifact hash no longer matches" {
        $output = Join-Path $testRoot "corrupt-artifact-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        $weights = [double[]]@(0)
        $runId = New-ValidResumeRun -OutputDirectory $output -Weights $weights -Seed 994
        Add-Content -LiteralPath (Join-Path $output "$runId-scaler.jsonl") '{"corrupt":true}'

        Assert-ThrowsWithMessage {
            Initialize-MatchedExperimentOutputDirectory `
                -OutputDirectory $output -Resume -SkipRuns 1 -FeedbackWeights $weights -Repetitions 1 -RunOrderSeed 994
        } "*SHA-256 mismatch*"
    }

    It "rejects resume when a raw artifact is truncated or malformed" {
        $output = Join-Path $testRoot "truncated-artifact-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        $weights = [double[]]@(0)
        $runId = New-ValidResumeRun -OutputDirectory $output -Weights $weights -Seed 995
        Set-Content -LiteralPath (Join-Path $output "$runId-loadgen.jsonl") '{"run_id":'
        $summaryPath = Join-Path $output "$runId-summary.json"
        $summary = Get-Content -LiteralPath $summaryPath -Raw | ConvertFrom-Json
        $summary.artifact_sha256."$runId-loadgen.jsonl" = (Get-FileHash -LiteralPath (Join-Path $output "$runId-loadgen.jsonl") -Algorithm SHA256).Hash
        $summary | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $summaryPath
        $integrityPath = Join-Path $output "$runId-integrity.json"
        $integrity = Get-Content -LiteralPath $integrityPath -Raw | ConvertFrom-Json
        $integrity.artifact_sha256."$runId-loadgen.jsonl" = (Get-FileHash -LiteralPath (Join-Path $output "$runId-loadgen.jsonl") -Algorithm SHA256).Hash
        $integrity | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $integrityPath

        Assert-ThrowsWithMessage {
            Initialize-MatchedExperimentOutputDirectory `
                -OutputDirectory $output -Resume -SkipRuns 1 -FeedbackWeights $weights -Repetitions 1 -RunOrderSeed 995
        } "*Cannot resume from*"
    }

    It "rejects resume when run metadata is corrupted" {
        $output = Join-Path $testRoot "corrupt-metadata-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        $weights = [double[]]@(0)
        $runId = New-ValidResumeRun -OutputDirectory $output -Weights $weights -Seed 996
        $metadataPath = Join-Path $output "$runId-run.json"
        $metadata = Get-Content -LiteralPath $metadataPath -Raw | ConvertFrom-Json
        $metadata.status = "tampered"
        $metadata | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $metadataPath

        Assert-ThrowsWithMessage {
            Initialize-MatchedExperimentOutputDirectory `
                -OutputDirectory $output -Resume -SkipRuns 1 -FeedbackWeights $weights -Repetitions 1 -RunOrderSeed 996
        } "*integrity SHA-256 mismatch*"
    }

    It "rejects resume when a run summary is corrupted" {
        $output = Join-Path $testRoot "corrupt-summary-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        $weights = [double[]]@(0)
        $runId = New-ValidResumeRun -OutputDirectory $output -Weights $weights -Seed 997
        $summaryPath = Join-Path $output "$runId-summary.json"
        $summary = Get-Content -LiteralPath $summaryPath -Raw | ConvertFrom-Json
        $summary.eligible_for_comparison = $false
        $summary | ConvertTo-Json -Depth 10 | Set-Content -LiteralPath $summaryPath

        Assert-ThrowsWithMessage {
            Initialize-MatchedExperimentOutputDirectory `
                -OutputDirectory $output -Resume -SkipRuns 1 -FeedbackWeights $weights -Repetitions 1 -RunOrderSeed 997
        } "*integrity SHA-256 mismatch*"
    }

    It "refuses resume when the campaign summary already exists" {
        $output = Join-Path $testRoot "completed-output"
        New-Item -ItemType Directory -Path $output | Out-Null
        Set-Content -LiteralPath (Join-Path $output "campaign-summary.json") -Value '{"runs":[]}'

        Assert-ThrowsWithMessage {
            Initialize-MatchedExperimentOutputDirectory `
                -OutputDirectory $output -Resume -SkipRuns 1 -FeedbackWeights @(0) -Repetitions 1
        } "*campaign-summary.json already exists*"
    }

    It "does not overwrite an existing campaign summary at write time" {
        $path = Join-Path $testRoot "campaign-summary.json"
        Set-Content -LiteralPath $path -Value '{"preserve":true}'
        $before = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash

        Assert-ThrowsWithMessage {
            Write-MatchedExperimentCampaignSummary -Path $path -Summary ([ordered]@{ runs = @() })
        } "*already exists*"
        (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash | Should Be $before
    }

    It "writes a campaign summary when the destination does not exist" {
        $path = Join-Path $testRoot "new-campaign-summary.json"
        Write-MatchedExperimentCampaignSummary -Path $path -Summary ([ordered]@{ runs = @() })

        (Test-Path -LiteralPath $path -PathType Leaf) | Should Be $true
        (Get-Content -LiteralPath $path -Raw | ConvertFrom-Json).runs.Count | Should Be 0
    }
}
