param(
    [ValidateSet("google", "alibaba", "synthetic")]
    [string] $TraceType = "synthetic",
    [int] $StepDurationSeconds = 5,
    [int] $WarmupSeconds = 60,
    [int] $InitialReplicas = 2,
    [int] $RunOrderSeed = 20261016,
    [string] $Namespace = "default",
    [string] $OutputDirectory = ".\experiment-results",
    [ValidateRange(1, 900)]
    [int] $SettleTimeoutSeconds = 120,
    [double[]] $FeedbackWeights = @(-1, 0, 0.1, 0.3, 0.5, 0.7, 1.0),
    [ValidateRange(1, 100)]
    [int] $Repetitions = 1,
    [ValidateRange(0, 1000)]
    [int] $SkipRuns = 0,
    [switch] $Resume
)

$ErrorActionPreference = "Stop"
$outputHelperPath = Join-Path $PSScriptRoot "MatchedExperimentOutput.psm1"
Import-Module $outputHelperPath -Force
$originalLocustReplicas = $null
$jobFile = $null
$campaignOutcomes = @()

if ($StepDurationSeconds -lt 1 -or $WarmupSeconds -lt 0 -or $InitialReplicas -lt 1) {
    throw "StepDurationSeconds and InitialReplicas must be positive; WarmupSeconds cannot be negative."
}
if ($FeedbackWeights.Count -eq 0 -or @($FeedbackWeights | Where-Object { $_ -lt -1 -or $_ -gt 1 }).Count -gt 0) {
    throw "FeedbackWeights must contain values in [0, 1], with -1 reserved for the custom reactive baseline."
}
if (@($FeedbackWeights | Where-Object { $_ -eq -1 }).Count -gt 1) {
    throw "FeedbackWeights may contain the custom reactive baseline (-1) only once."
}
if (@($FeedbackWeights | Select-Object -Unique).Count -ne $FeedbackWeights.Count) {
    throw "FeedbackWeights must not contain duplicates."
}
if ($SkipRuns -gt $FeedbackWeights.Count * $Repetitions) {
    throw "SkipRuns cannot exceed the total planned runs."
}

$outputState = Initialize-MatchedExperimentOutputDirectory `
    -OutputDirectory $OutputDirectory `
    -Resume:$Resume `
    -SkipRuns $SkipRuns `
    -FeedbackWeights $FeedbackWeights `
    -Repetitions $Repetitions `
    -RunOrderSeed $RunOrderSeed
$OutputDirectory = $outputState.OutputDirectory
$preexistingRunOutcomes = @($outputState.PreexistingRunOutcomes)
$campaignPosition = 0

function Invoke-Kubectl {
    param([string[]] $Arguments)
    & kubectl @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "kubectl $($Arguments -join ' ') failed with exit code $LASTEXITCODE."
    }
}

function Get-ToolOutput {
    param([string] $Command, [string[]] $Arguments)
    if (-not (Get-Command $Command -ErrorAction SilentlyContinue)) {
        return "unavailable: $Command not found"
    }
    $output = & $Command @Arguments 2>&1
    if ($LASTEXITCODE -ne 0) {
        return "unavailable (exit $LASTEXITCODE): $($output -join ' ')"
    }
    return ($output -join "`n")
}

function ConvertTo-UtcDateTimeOffset {
    param([object] $Value)

    if ($Value -is [DateTimeOffset]) {
        return $Value.ToUniversalTime()
    }
    if ($Value -is [DateTime]) {
        return ([DateTimeOffset]$Value.ToUniversalTime())
    }
    return [DateTimeOffset]::Parse(
        [string]$Value,
        [Globalization.CultureInfo]::InvariantCulture,
        [Globalization.DateTimeStyles]::AssumeUniversal
    ).ToUniversalTime()
}

function Stop-Scaler {
    param([string] $RunId)

    Invoke-Kubectl @("scale", "deployment/predictive-scaler", "--namespace", $Namespace, "--replicas=0")
    $stopDeadline = [DateTime]::UtcNow.AddMinutes(2)
    do {
        $podsJson = & kubectl get pods --namespace $Namespace -l app=scaler -o json
        if ($LASTEXITCODE -ne 0) {
            throw "Unable to inspect scaler pods after run $RunId."
        }
        $scalerPodCount = @((($podsJson | ConvertFrom-Json).items)).Count
        if ($scalerPodCount -eq 0) {
            return
        }
        Start-Sleep -Seconds 2
    } while ([DateTime]::UtcNow -lt $stopDeadline)
    throw "Scaler pod did not terminate cleanly after run $RunId."
}

function Get-ReadyScalerPlacement {
    $podsJson = & kubectl get pods --namespace $Namespace -l "app=scaler" -o json
    if ($LASTEXITCODE -ne 0) {
        throw "Unable to inspect the scaler pod placement."
    }
    $readyPods = @(
        (($podsJson | ConvertFrom-Json).items) |
            Where-Object {
                $_.status.phase -eq "Running" -and
                $_.spec.nodeName -and
                @($_.status.containerStatuses | Where-Object { $_.ready }).Count -gt 0
            }
    )
    if ($readyPods.Count -ne 1) {
        throw "Expected exactly one Ready scaler pod, found $($readyPods.Count)."
    }
    return [ordered]@{
        name = $readyPods[0].metadata.name
        node_name = $readyPods[0].spec.nodeName
    }
}

function Wait-ForScalerSettlement {
    param(
        [string] $RunId,
        [int] $TimeoutSeconds
    )

    $remotePath = "/var/lib/predictive-autoscaler/experiment.$RunId.jsonl"
    $deadline = [DateTime]::UtcNow.AddSeconds($TimeoutSeconds)
    $lastPendingActions = 0
    $lastPendingReadiness = 0
    $settledSince = $null
    do {
        $recordsJsonl = & kubectl exec deployment/predictive-scaler --namespace $Namespace -c scaler -- cat $remotePath 2>&1
        if ($LASTEXITCODE -ne 0) {
            return [ordered]@{
                status = "unavailable"
                pending_scale_actions = $null
                pending_readiness = $null
                error = "Unable to inspect live scaler records while waiting for settlement: $($recordsJsonl -join ' ')."
            }
        }

        $executedActions = @{}
        $readyActions = @{}
        $acceptedActions = @{}
        $scaleUps = @{}
        foreach ($line in $recordsJsonl) {
            if (-not $line.Trim()) { continue }
            try {
                $record = $line | ConvertFrom-Json
            }
            catch {
                return [ordered]@{
                    status = "unavailable"
                    pending_scale_actions = $null
                    pending_readiness = $null
                    error = "Unable to parse live scaler JSONL while waiting for settlement: $($_.Exception.Message)"
                }
            }
            $actionId = [string]$record.payload.action_id
            if (-not $actionId) { continue }
            switch ($record.record_type) {
                "scale_action" {
                    if ($record.payload.outcome -eq "accepted") {
                        $acceptedActions[$actionId] = $true
                    }
                }
                "scale_execution" {
                    $executedActions[$actionId] = $true
                    if ([int]$record.payload.to_replicas -gt [int]$record.payload.from_replicas) {
                        $scaleUps[$actionId] = $true
                    }
                }
                "scale_readiness" {
                    $readyActions[$actionId] = $true
                }
            }
        }
        $lastPendingActions = @($acceptedActions.Keys | Where-Object { -not $executedActions.ContainsKey($_) }).Count
        $lastPendingReadiness = @($scaleUps.Keys | Where-Object { -not $readyActions.ContainsKey($_) }).Count
        if ($lastPendingActions -eq 0 -and $lastPendingReadiness -eq 0) {
            if ($null -eq $settledSince) {
                $settledSince = [DateTime]::UtcNow
            }
            if (([DateTime]::UtcNow - $settledSince).TotalSeconds -ge 10) {
                return [ordered]@{
                    status = "settled"
                    pending_scale_actions = 0
                    pending_readiness = 0
                    error = $null
                }
            }
        } else {
            $settledSince = $null
        }
        if ([DateTime]::UtcNow -ge $deadline) { break }
        Start-Sleep -Seconds ([Math]::Min(5, [Math]::Max(1, $TimeoutSeconds)))
    } while ([DateTime]::UtcNow -lt $deadline)

    return [ordered]@{
        status = "timed_out"
        pending_scale_actions = $lastPendingActions
        pending_readiness = $lastPendingReadiness
        error = "Scaler settlement exceeded ${TimeoutSeconds}s with $lastPendingActions pending scale actions and $lastPendingReadiness pending readiness operations."
    }
}

function Get-RateInvalidReasonCounts {
    param([object[]] $Snapshots)

    $counts = @{}
    foreach ($snapshot in $Snapshots) {
        foreach ($sample in @($snapshot.payload.pod_samples)) {
            if ($sample.rate_valid -or -not $sample.rate_invalid_reason) { continue }
            $reason = [string]$sample.rate_invalid_reason
            if (-not $counts.ContainsKey($reason)) { $counts[$reason] = 0 }
            $counts[$reason]++
        }
    }
    return $counts
}

try {
    $locustReplicaText = & kubectl get deployment/locust-tester --namespace $Namespace -o "jsonpath={.spec.replicas}"
    if ($LASTEXITCODE -ne 0 -or "$locustReplicaText" -notmatch '^\d+$') {
        throw "Unable to determine the locust-tester replica count in namespace $Namespace."
    }
    $originalLocustReplicas = [int]$locustReplicaText
    Invoke-Kubectl @("scale", "deployment/locust-tester", "--namespace", $Namespace, "--replicas=0")
    $locustStopDeadline = [DateTime]::UtcNow.AddMinutes(2)
    do {
        $locustPodsJson = & kubectl get pods --namespace $Namespace -l app=locust-tester -o json
        if ($LASTEXITCODE -ne 0) {
            throw "Unable to verify that locust-tester stopped."
        }
        if (@((($locustPodsJson | ConvertFrom-Json).items)).Count -eq 0) {
            break
        }
        Start-Sleep -Seconds 2
    } while ([DateTime]::UtcNow -lt $locustStopDeadline)
    if (@((($locustPodsJson | ConvertFrom-Json).items)).Count -ne 0) {
        throw "locust-tester pods remained active; refusing to start controlled runs."
    }
    Write-Host "locust-tester is stopped; controlled runs are isolated from background load."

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
        $campaignPosition++
        if ($campaignPosition -le $SkipRuns) {
            continue
        }
        $locustPodsJson = & kubectl get pods --namespace $Namespace -l app=locust-tester -o json
        if ($LASTEXITCODE -ne 0 -or @((($locustPodsJson | ConvertFrom-Json).items)).Count -ne 0) {
            throw "locust-tester is not stopped; refusing to start a controlled run."
        }
        $weight = $orderedWeights[$runIndex]
        $runId = [guid]::NewGuid().ToString()
        if (@(Get-ChildItem -LiteralPath $OutputDirectory -Filter "$runId-*" -Force).Count -gt 0) {
            throw "Run ID collision detected; refusing to overwrite existing artifacts for $runId."
        }
        $jobSuffix = $runId.Replace("-", "").Substring(0, 8)
        $jobName = "autoscale-run-$jobSuffix"
        if ($weight -eq -1) {
            $controllerName = "Custom Reactive Baseline (last value)"
            $predictorMode = "reactive"
            $hybridMode = "false"
            $weightText = "0.3"
            $reportedWeight = $null
            $runLabel = "reactive baseline"
        } elseif ($weight -eq 0) {
            $controllerName = "Adaptive Window"
            $predictorMode = "adaptive_window"
            $hybridMode = "false"
            $weightText = "0.0"
            $reportedWeight = 0.0
            $runLabel = "Adaptive Window"
        } else {
            $controllerName = "Adaptive Hybrid"
            $predictorMode = "adaptive_window"
            $hybridMode = "true"
            $weightText = $weight.ToString("0.0", [Globalization.CultureInfo]::InvariantCulture)
            $reportedWeight = $weight
            $runLabel = "hybrid lambda=$weightText"
        }
        $targetUrl = "http://demo-app-service.$Namespace.svc.cluster.local:8080/"
        $loadgenRecordPath = "/var/lib/predictive-autoscaler/loadgen.$runId.jsonl"
        $startedAt = [DateTime]::UtcNow
        $jobFile = Join-Path ([IO.Path]::GetTempPath()) "$jobName.json"

        Write-Host "Starting matched run $runId (trace=$TraceType, controller=$runLabel)"

        Stop-Scaler $runId
        Invoke-Kubectl @("scale", "deployment/demo-app", "--namespace", $Namespace, "--replicas=$InitialReplicas")
        Invoke-Kubectl @("rollout", "status", "deployment/demo-app", "--namespace", $Namespace, "--timeout=5m")
        Invoke-Kubectl @("rollout", "restart", "deployment/demo-app", "--namespace", $Namespace)
        Invoke-Kubectl @("rollout", "status", "deployment/demo-app", "--namespace", $Namespace, "--timeout=5m")

        Invoke-Kubectl @(
            "set", "env", "deployment/predictive-scaler", "--namespace", $Namespace,
            "PREDICTOR_MODE=$predictorMode",
            "HYBRID_MODE=$hybridMode",
            "HYBRID_FEEDBACK_WEIGHT=$weightText",
            "WORKLOAD_TRACE=$TraceType",
            "EXPERIMENT_RUN_ID=$runId",
            "EXPERIMENT_WARMUP_SECONDS=$WarmupSeconds",
            "LOADGEN_LOG_PATH=$loadgenRecordPath",
            "INITIAL_REPLICAS=$InitialReplicas",
            "INTERVAL_SEC=$StepDurationSeconds",
            "CONCURRENCY=32",
            "REQUEST_QUEUE_SIZE=64",
            "REQUEST_TIMEOUT=10s",
            "WINDOW_SIZE=5",
            "PREDICTION_HORIZON=2",
            "COLLECTION_INTERVAL=5s",
            "SCALING_INTERVAL=10s",
            "SCALE_COOLDOWN=30s",
            "HISTORY_SIZE=60",
            "COST_PER_REPLICA_HOUR=0.05",
            "WATTS_PER_REPLICA=5",
            "MIN_REPLICAS=1",
            "MAX_REPLICAS=0",
            "TARGET_RPS_PER_REPLICA=10"
        )
        Invoke-Kubectl @("scale", "deployment/predictive-scaler", "--namespace", $Namespace, "--replicas=1")
        Invoke-Kubectl @("rollout", "status", "deployment/predictive-scaler", "--namespace", $Namespace, "--timeout=5m")
        $runScalerPlacement = Get-ReadyScalerPlacement
        $runNodeName = $runScalerPlacement.node_name

        if ($WarmupSeconds -gt 0) {
            Write-Host "Warm-up period: $WarmupSeconds seconds"
            Start-Sleep -Seconds $WarmupSeconds
        }

        $measurementStartStateJson = & kubectl get deployment/demo-app --namespace $Namespace -o json
        if ($LASTEXITCODE -ne 0) {
            throw "Unable to capture demo-app replica state at measurement start."
        }
        $measurementStartState = $measurementStartStateJson | ConvertFrom-Json
        $measurementStartReplicas = [ordered]@{
            desired = [int]$measurementStartState.spec.replicas
            actual  = [int]$measurementStartState.status.replicas
            ready   = [int]$measurementStartState.status.readyReplicas
        }
        if ($measurementStartReplicas.desired -ne $InitialReplicas -or
            $measurementStartReplicas.actual -ne $InitialReplicas -or
            $measurementStartReplicas.ready -ne $InitialReplicas) {
            throw "Measurement started with an unexpected demo-app replica state: $($measurementStartReplicas | ConvertTo-Json -Compress)."
        }
        $measurementStart = [DateTime]::UtcNow

        $job = @{
            apiVersion = "batch/v1"
            kind = "Job"
            metadata = @{ name = $jobName; namespace = $Namespace }
            spec = @{
                backoffLimit = 0
                ttlSecondsAfterFinished = 86400
                template = @{
                    spec = @{
                        restartPolicy = "Never"
                        nodeName = $runNodeName
                        containers = @(@{
                            name = "trace-workload"
                            image = "trace-workload:latest"
                            imagePullPolicy = "IfNotPresent"
                            env = @(
                                @{ name = "TRACE_TYPE"; value = $TraceType },
                                @{ name = "TARGET_URL"; value = $targetUrl },
                                @{ name = "INTERVAL_SEC"; value = "$StepDurationSeconds" },
                                @{ name = "CONCURRENCY"; value = "32" },
                                @{ name = "REQUEST_TIMEOUT"; value = "10s" },
                                @{ name = "EXPERIMENT_RUN_ID"; value = $runId },
                                @{ name = "LOADGEN_LOG_PATH"; value = $loadgenRecordPath }
                            )
                            volumeMounts = @(@{ name = "experiment-data"; mountPath = "/var/lib/predictive-autoscaler" })
                        })
                        volumes = @(@{
                            name = "experiment-data"
                            persistentVolumeClaim = @{ claimName = "predictive-autoscaler-experiment-data" }
                        })
                    }
                }
            }
        }

        $jobJson = $job | ConvertTo-Json -Depth 20
        [IO.File]::WriteAllText($jobFile, $jobJson, [Text.UTF8Encoding]::new($false))
        Invoke-Kubectl @("apply", "-f", $jobFile)
        $jobFailure = $null
        try {
            Invoke-Kubectl @("wait", "--for=condition=complete", "job/$jobName", "--namespace", $Namespace, "--timeout=30m")
        }
        catch {
            $jobFailure = $_
        }
        $settlement = if ($jobFailure) {
            [ordered]@{
                status = "skipped_load_generator_failure"
                pending_scale_actions = $null
                pending_readiness = $null
                error = "Settlement wait skipped because the load-generator Job did not complete."
            }
        } else {
            Write-Host "Waiting up to $SettleTimeoutSeconds seconds for scale actions and readiness to settle."
            Wait-ForScalerSettlement -RunId $runId -TimeoutSeconds $SettleTimeoutSeconds
        }
        if ($settlement.status -eq "settled") {
            Write-Host "Scaler actions and readiness are settled."
        } else {
            Write-Warning "Run $runId did not reach settlement: $($settlement.error)"
        }
        $artifactErrors = @()
        $copiedArtifacts = @()

        $loadgenLog = & kubectl logs "job/$jobName" --namespace $Namespace
        if ($LASTEXITCODE -eq 0) {
            $loadgenLog | Set-Content -LiteralPath (Join-Path $OutputDirectory "$runId-loadgen.log") -Encoding utf8
            $copiedArtifacts += "$runId-loadgen.log"
        } else {
            $artifactErrors += "Failed to retrieve the load-generator log."
        }
        if ($jobFailure) {
            Invoke-Kubectl @("delete", "job/$jobName", "--namespace", $Namespace, "--ignore-not-found=true", "--wait=true")
        }

        $scalerLog = & kubectl logs "deployment/predictive-scaler" --namespace $Namespace
        if ($LASTEXITCODE -eq 0) {
            $scalerLog | Set-Content -LiteralPath (Join-Path $OutputDirectory "$runId-scaler.log") -Encoding utf8
            $copiedArtifacts += "$runId-scaler.log"
        } else {
            $artifactErrors += "Failed to retrieve the scaler log."
        }

        $podOutput = Get-ToolOutput "kubectl" @("get", "pods", "--namespace", $Namespace, "-o", "json")
        $scalerPlacement = Get-ReadyScalerPlacement
        if ($scalerPlacement.node_name -ne $runNodeName) {
            throw "Scaler moved from node $runNodeName to $($scalerPlacement.node_name) during run $runId; PVC artifacts may be split across node-local storage."
        }
        $scalerPod = $scalerPlacement.name
        $artifactPodName = "autoscale-artifacts-$jobSuffix"
        $artifactPodFile = Join-Path ([IO.Path]::GetTempPath()) "$artifactPodName.json"
        $artifactPodCreated = $false
        $artifactPodReady = $false
        if (-not $scalerPod) {
            $artifactErrors += "Unable to find the scaler pod to retrieve experiment artifacts."
        } else {
            $artifactPod = @{
                apiVersion = "v1"
                kind = "Pod"
                metadata = @{ name = $artifactPodName; namespace = $Namespace }
                spec = @{
                    restartPolicy = "Never"
                    nodeName = $scalerPlacement.node_name
                    containers = @(@{
                        name = "artifact-reader"
                        image = "scaler:latest"
                        imagePullPolicy = "IfNotPresent"
                        command = @("/bin/sh", "-c", "sleep 1800")
                        volumeMounts = @(@{ name = "experiment-data"; mountPath = "/var/lib/predictive-autoscaler" })
                    })
                    volumes = @(@{
                        name = "experiment-data"
                        persistentVolumeClaim = @{ claimName = "predictive-autoscaler-experiment-data" }
                    })
                }
            }
            try {
                [IO.File]::WriteAllText($artifactPodFile, ($artifactPod | ConvertTo-Json -Depth 20), [Text.UTF8Encoding]::new($false))
                Invoke-Kubectl @("apply", "-f", $artifactPodFile)
                $artifactPodCreated = $true
                Invoke-Kubectl @("wait", "--for=condition=Ready", "pod/$artifactPodName", "--namespace", $Namespace, "--timeout=2m")
                $artifactPodReady = $true
            }
            catch {
                $artifactErrors += "Unable to start a PVC reader before scaler shutdown: $($_.Exception.Message)"
            }
        }
        Stop-Scaler $runId
        if ($artifactPodReady) {
            foreach ($artifact in @(
                @{ Remote = "/var/lib/predictive-autoscaler/experiment.$runId.jsonl"; Local = "$runId-scaler.jsonl" },
                @{ Remote = "/var/lib/predictive-autoscaler/experiment.$runId.jsonl.manifest.json"; Local = "$runId-manifest.json" },
                @{ Remote = $loadgenRecordPath; Local = "$runId-loadgen.jsonl" }
            )) {
                $encodedArtifact = & kubectl exec --namespace $Namespace $artifactPodName -- base64 $artifact.Remote
                if ($LASTEXITCODE -ne 0) {
                    $artifactErrors += "Failed to read $($artifact.Remote) from the PVC reader pod."
                    continue
                }
                try {
                    $artifactBytes = [Convert]::FromBase64String(($encodedArtifact -join "").Trim())
                    [IO.File]::WriteAllBytes((Join-Path $OutputDirectory $artifact.Local), $artifactBytes)
                    $copiedArtifacts += $artifact.Local
                }
                catch {
                    $artifactErrors += "Failed to decode $($artifact.Remote): $($_.Exception.Message)"
                }
            }
            & kubectl delete pod $artifactPodName --namespace $Namespace --wait=true
            if ($LASTEXITCODE -ne 0) {
                $artifactErrors += "Failed to remove the temporary artifact reader pod."
            } else {
                $artifactPodCreated = $false
            }
        }
        if ($artifactPodCreated) {
            & kubectl delete pod $artifactPodName --namespace $Namespace --ignore-not-found=true --wait=true
            if ($LASTEXITCODE -ne 0) {
                $artifactErrors += "Failed to remove the temporary artifact reader pod."
            }
        }
        if (Test-Path -LiteralPath $artifactPodFile) {
            Remove-Item -LiteralPath $artifactPodFile -Force -ErrorAction SilentlyContinue
        }

        $traceVersion = $null
        $traceHash = $null
        $loadgenPath = Join-Path $OutputDirectory "$runId-loadgen.jsonl"
        if (Test-Path -LiteralPath $loadgenPath) {
            try {
                $firstLoadgenRecord = Get-Content -LiteralPath $loadgenPath -TotalCount 1 | ConvertFrom-Json
                $traceVersion = $firstLoadgenRecord.trace_version
                $traceHash = $firstLoadgenRecord.trace_hash
            }
            catch {
                $artifactErrors += "Unable to parse the first load-generator JSONL record: $($_.Exception.Message)"
            }
        }
        $manifestPath = Join-Path $OutputDirectory "$runId-manifest.json"
        $scalerRecordsPath = Join-Path $OutputDirectory "$runId-scaler.jsonl"
        $summaryPath = Join-Path $OutputDirectory "$runId-summary.json"
        $manifestData = $null
        $scalerRecords = @()
        $loadgenRecords = @()
        foreach ($requiredArtifact in @($manifestPath, $scalerRecordsPath, $loadgenPath)) {
            if (-not (Test-Path -LiteralPath $requiredArtifact -PathType Leaf)) {
                $artifactErrors += "Required artifact is missing: $([IO.Path]::GetFileName($requiredArtifact))."
            }
        }
        if (Test-Path -LiteralPath $manifestPath -PathType Leaf) {
            try {
                $manifestData = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
                if ($manifestData.run_id -ne $runId) {
                    throw "manifest run_id is $($manifestData.run_id), expected $runId"
                }
            }
            catch {
                $artifactErrors += "Manifest validation failed: $($_.Exception.Message)"
            }
        }
        if (Test-Path -LiteralPath $scalerRecordsPath -PathType Leaf) {
            try {
                foreach ($line in Get-Content -LiteralPath $scalerRecordsPath) {
                    if (-not $line.Trim()) { continue }
                    $record = $line | ConvertFrom-Json
                    if ($record.run_id -ne $runId) {
                        throw "scaler record run_id is $($record.run_id), expected $runId"
                    }
                    $scalerRecords += $record
                }
                if ($scalerRecords.Count -eq 0) {
                    throw "scaler JSONL contains no records"
                }
            }
            catch {
                $artifactErrors += "Scaler JSONL validation failed: $($_.Exception.Message)"
            }
        }
        if (Test-Path -LiteralPath $loadgenPath -PathType Leaf) {
            try {
                foreach ($line in Get-Content -LiteralPath $loadgenPath) {
                    if (-not $line.Trim()) { continue }
                    $record = $line | ConvertFrom-Json
                    if ($record.run_id -ne $runId) {
                        throw "load-generator record run_id is $($record.run_id), expected $runId"
                    }
                    $loadgenRecords += $record
                }
                if ($loadgenRecords.Count -eq 0) {
                    throw "load-generator JSONL contains no records"
                }
                $stepMatch = [regex]::Match(($loadgenLog -join "`n"), 'steps=(\d+)')
                if (-not $stepMatch.Success) {
                    throw "load-generator log does not identify the expected trace step count"
                }
                if (-not $jobFailure -and $loadgenRecords.Count -ne [int]$stepMatch.Groups[1].Value) {
                    throw "load-generator record count $($loadgenRecords.Count) does not match the trace step count in its log"
                }
                if ($jobFailure -and $loadgenRecords.Count -ne [int]$stepMatch.Groups[1].Value) {
                    $artifactErrors += "Load-generator job ended before all trace steps were recorded ($($loadgenRecords.Count)/$($stepMatch.Groups[1].Value)); partial JSONL retained."
                }
            }
            catch {
                $artifactErrors += "Load-generator JSONL validation failed: $($_.Exception.Message)"
            }
        }

        $snapshotRecords = @($scalerRecords | Where-Object { $_.record_type -eq "snapshot" })
        $completeSnapshots = @($snapshotRecords | Where-Object { $_.payload.window_complete })
        $incompleteSnapshots = @($snapshotRecords | Where-Object { -not $_.payload.window_complete })
        $snapshotsWithMissingPods = @($incompleteSnapshots | Where-Object { $_.payload.missing_pods -gt 0 })
        $snapshotsWithInvalidRates = @($incompleteSnapshots | Where-Object { $_.payload.rate_invalid_pods -gt 0 })
        $snapshotsWithUnreadyReplicas = @($snapshotRecords | Where-Object {
            $_.payload.ready_replicas -lt $_.payload.replicas
        })
        $snapshotsWithControllerTargetMismatch = @($snapshotRecords | Where-Object {
            $_.payload.replicas -ne $_.payload.desired_replicas
        })
        $measurementStartRecords = @($scalerRecords | Where-Object { $_.record_type -eq "measurement_start" })
        $measurementEndRecords = @($scalerRecords | Where-Object { $_.record_type -eq "measurement_end" })
        $loadgenStepDurationSeconds = [double](($loadgenRecords | Measure-Object -Property wall_duration_sec -Sum).Sum)
        $loadgenTimestampSpanSeconds = $null
        $loadgenTimestampDiscrepancySeconds = $null
        if ($loadgenRecords.Count -gt 0) {
            try {
                $loadgenTimestampSpanSeconds = (
                    (ConvertTo-UtcDateTimeOffset $loadgenRecords[-1].end_time) -
                    (ConvertTo-UtcDateTimeOffset $loadgenRecords[0].start_time)
                ).TotalSeconds
                $loadgenTimestampDiscrepancySeconds = $loadgenTimestampSpanSeconds - $loadgenStepDurationSeconds
            }
            catch {
                $artifactErrors += "Unable to calculate load-generator timestamp/monotonic-duration discrepancy: $($_.Exception.Message)"
            }
        }
        $expectedSnapshotCount = $null
        if ($measurementStartRecords.Count -eq 1 -and $measurementEndRecords.Count -eq 1 -and $loadgenRecords.Count -gt 0 -and $manifestData) {
            $intervalMatch = [regex]::Match([string]$manifestData.configuration.scaling_interval, '^(\d+(?:\.\d+)?)(ms|s|m)$')
            if ($intervalMatch.Success) {
                $intervalValue = [double]::Parse($intervalMatch.Groups[1].Value, [Globalization.CultureInfo]::InvariantCulture)
                $scalingIntervalSeconds = switch ($intervalMatch.Groups[2].Value) {
                    "ms" { $intervalValue / 1000.0 }
                    "s" { $intervalValue }
                    "m" { $intervalValue * 60.0 }
                }
                $measurementStartElapsedMs = [double]$measurementStartRecords[0].elapsed_ms
                $measurementEndElapsedMs = [double]$measurementEndRecords[0].elapsed_ms
                if ($scalingIntervalSeconds -gt 0 -and $measurementEndElapsedMs -ge $measurementStartElapsedMs) {
                    $expectedSnapshotCount = [int][Math]::Floor(
                        ($measurementEndElapsedMs - $measurementStartElapsedMs) / ($scalingIntervalSeconds * 1000.0)
                    ) + 1
                    $measurementStart = (ConvertTo-UtcDateTimeOffset $measurementStartRecords[0].payload.timestamp).UtcDateTime
                } else {
                    $artifactErrors += "Measurement monotonic elapsed time is invalid or negative."
                }
            } else {
                $artifactErrors += "Manifest scaling interval has an unsupported format."
            }
        } else {
            $artifactErrors += "Expected exactly one measurement_start and measurement_end event plus load-generator records."
        }
        if ($null -eq $expectedSnapshotCount -or $expectedSnapshotCount -lt 1) {
            $artifactErrors += "Unable to determine expected measurement snapshots from monotonic measurement events and the manifest scaling interval."
        }
        $scaleUpSnapshotMap = @{}
        $scaleDownSnapshotMap = @{}
        $lastSnapshotElapsedMs = if ($snapshotRecords.Count -gt 0) {
            [double](($snapshotRecords | Measure-Object -Property elapsed_ms -Maximum).Maximum)
        } else {
            0.0
        }
        $scaleActionRecordsByID = @{}
        foreach ($actionRecord in @($scalerRecords | Where-Object { $_.record_type -eq "scale_action" })) {
            if ($actionRecord.payload.action_id) {
                $scaleActionRecordsByID[[string]$actionRecord.payload.action_id] = $actionRecord
            }
        }
        foreach ($executionRecord in @($scalerRecords | Where-Object { $_.record_type -eq "scale_execution" })) {
            $transition = $executionRecord.payload
            $direction = if ($transition.desired_replicas -gt $transition.from_replicas) { "up" } elseif ($transition.desired_replicas -lt $transition.from_replicas) { "down" } else { $null }
            if (-not $direction) { continue }
            $transitionStartElapsedMs = [double]$executionRecord.elapsed_ms
            if ($scaleActionRecordsByID.ContainsKey([string]$transition.action_id)) {
                $transitionStartElapsedMs = [double]$scaleActionRecordsByID[[string]$transition.action_id].elapsed_ms
            }
            $executionElapsedMs = [double]$executionRecord.elapsed_ms
            $transitionEndElapsedMs = $lastSnapshotElapsedMs
            if ($direction -eq "up") {
                $readinessRecord = $scalerRecords | Where-Object {
                    $_.record_type -eq "scale_readiness" -and $_.payload.action_id -eq $transition.action_id
                } | Select-Object -First 1
                if ($readinessRecord) {
                    $baselineReadySnapshot = $snapshotRecords | Where-Object {
                        [double]$_.elapsed_ms -ge [double]$readinessRecord.elapsed_ms -and
                            $_.payload.window_complete
                    } | Select-Object -First 1
                    if ($baselineReadySnapshot) {
                        $transitionEndElapsedMs = [double]$baselineReadySnapshot.elapsed_ms
                    }
                }
            } else {
                $settledSnapshot = $snapshotRecords | Where-Object {
                    [double]$_.elapsed_ms -ge $executionElapsedMs -and
                        $_.payload.replicas -le $transition.desired_replicas -and
                        $_.payload.ready_replicas -ge $_.payload.replicas
                } | Select-Object -First 1
                if ($settledSnapshot) {
                    $transitionEndElapsedMs = [double]$settledSnapshot.elapsed_ms
                }
            }
            if ($transitionEndElapsedMs -lt $transitionStartElapsedMs) {
                $transitionEndElapsedMs = $transitionStartElapsedMs
            }
            $targetMap = if ($direction -eq "up") { $scaleUpSnapshotMap } else { $scaleDownSnapshotMap }
            foreach ($snapshotRecord in $snapshotRecords) {
                $snapshotElapsedMs = [double]$snapshotRecord.elapsed_ms
                if ($snapshotElapsedMs -ge $transitionStartElapsedMs -and $snapshotElapsedMs -le $transitionEndElapsedMs) {
                    $targetMap[[string]$snapshotRecord.elapsed_ms] = $snapshotRecord
                }
            }
        }
        $scaleUpSnapshots = @($scaleUpSnapshotMap.Values)
        $scaleDownSnapshots = @($scaleDownSnapshotMap.Values)
        $scaleUpCompleteSnapshots = @($scaleUpSnapshots | Where-Object { $_.payload.window_complete })
        $scaleDownCompleteSnapshots = @($scaleDownSnapshots | Where-Object { $_.payload.window_complete })
        $scaleUpIncompleteSnapshots = @($scaleUpSnapshots | Where-Object { -not $_.payload.window_complete })
        $scaleDownIncompleteSnapshots = @($scaleDownSnapshots | Where-Object { -not $_.payload.window_complete })
        $rateInvalidReasonCounts = Get-RateInvalidReasonCounts -Snapshots $incompleteSnapshots
        $scaleUpInvalidReasonCounts = Get-RateInvalidReasonCounts -Snapshots $scaleUpIncompleteSnapshots
        $scaleDownInvalidReasonCounts = Get-RateInvalidReasonCounts -Snapshots $scaleDownIncompleteSnapshots
        $completeSnapshotFraction = if ($snapshotRecords.Count -gt 0) {
            [Math]::Min(1.0, [double]$completeSnapshots.Count / [Math]::Max(1, $expectedSnapshotCount))
        } else {
            $null
        }
        if ($snapshotRecords.Count -eq 0) {
            $artifactErrors += "Scaler JSONL contains no measurement snapshots."
        }
        $artifactHashes = [ordered]@{}
        foreach ($artifactPath in @($manifestPath, $scalerRecordsPath, $loadgenPath)) {
            if (Test-Path -LiteralPath $artifactPath -PathType Leaf) {
                try {
                    $artifactHashes[[IO.Path]::GetFileName($artifactPath)] = (Get-FileHash -LiteralPath $artifactPath -Algorithm SHA256).Hash.ToLowerInvariant()
                }
                catch {
                    $artifactErrors += "Failed to hash $([IO.Path]::GetFileName($artifactPath)): $($_.Exception.Message)"
                }
            }
        }
        $comparisonEligible = $null -ne $completeSnapshotFraction -and
            $expectedSnapshotCount -gt 0 -and
            $completeSnapshotFraction -ge 0.80 -and
            $settlement.status -eq "settled" -and
            $artifactErrors.Count -eq 0 -and
            -not $jobFailure -and
            $null -ne $manifestData -and
            $manifestData.status -eq "completed"
        $summary = [ordered]@{
            schema_version = 1
            run_id = $runId
            artifact_integrity = if ($artifactErrors.Count -eq 0) { "verified" } else { "incomplete" }
            measurement_completeness_policy = "Retain every raw snapshot; use only window_complete=true snapshots in derived metrics; report expected and observed windows, plus scale-up/scale-down completeness and missing-pod/rate-baseline causes. Require at least 80% of expected measurement snapshots complete for cross-controller comparison."
            snapshot_count = $snapshotRecords.Count
            expected_measurement_snapshot_count = $expectedSnapshotCount
            complete_snapshot_count = $completeSnapshots.Count
            incomplete_snapshot_count = $incompleteSnapshots.Count
            complete_snapshot_fraction = $completeSnapshotFraction
            minimum_complete_snapshot_fraction = 0.80
            eligible_for_comparison = $comparisonEligible
            snapshots_with_missing_pods = $snapshotsWithMissingPods.Count
            snapshots_with_rate_invalid_pods = $snapshotsWithInvalidRates.Count
            rate_invalid_reason_counts = $rateInvalidReasonCounts
            snapshots_with_unready_replicas = $snapshotsWithUnreadyReplicas.Count
            snapshots_actual_differs_from_controller_target = $snapshotsWithControllerTargetMismatch.Count
            scale_up_completeness = [ordered]@{
                snapshot_count = $scaleUpSnapshots.Count
                complete_snapshot_count = $scaleUpCompleteSnapshots.Count
                incomplete_snapshot_count = $scaleUpIncompleteSnapshots.Count
                snapshots_with_missing_pods = @($scaleUpIncompleteSnapshots | Where-Object { $_.payload.missing_pods -gt 0 }).Count
                snapshots_with_rate_invalid_pods = @($scaleUpIncompleteSnapshots | Where-Object { $_.payload.rate_invalid_pods -gt 0 }).Count
                missing_pod_scrape_failures = [long](($scaleUpIncompleteSnapshots | Measure-Object { $_.payload.missing_pods } -Sum).Sum)
                invalid_rate_baseline_pods = [long](($scaleUpIncompleteSnapshots | Measure-Object { $_.payload.rate_invalid_pods } -Sum).Sum)
                rate_invalid_reason_counts = $scaleUpInvalidReasonCounts
                replica_states = @($scaleUpSnapshots | ForEach-Object {
                    [ordered]@{ timestamp = $_.timestamp; desired = $_.payload.desired_replicas; actual = $_.payload.replicas; ready = $_.payload.ready_replicas }
                })
            }
            scale_down_completeness = [ordered]@{
                snapshot_count = $scaleDownSnapshots.Count
                complete_snapshot_count = $scaleDownCompleteSnapshots.Count
                incomplete_snapshot_count = $scaleDownIncompleteSnapshots.Count
                snapshots_with_missing_pods = @($scaleDownIncompleteSnapshots | Where-Object { $_.payload.missing_pods -gt 0 }).Count
                snapshots_with_rate_invalid_pods = @($scaleDownIncompleteSnapshots | Where-Object { $_.payload.rate_invalid_pods -gt 0 }).Count
                missing_pod_scrape_failures = [long](($scaleDownIncompleteSnapshots | Measure-Object { $_.payload.missing_pods } -Sum).Sum)
                invalid_rate_baseline_pods = [long](($scaleDownIncompleteSnapshots | Measure-Object { $_.payload.rate_invalid_pods } -Sum).Sum)
                rate_invalid_reason_counts = $scaleDownInvalidReasonCounts
                replica_states = @($scaleDownSnapshots | ForEach-Object {
                    [ordered]@{ timestamp = $_.timestamp; desired = $_.payload.desired_replicas; actual = $_.payload.replicas; ready = $_.payload.ready_replicas }
                })
            }
            load_generator_steps = $loadgenRecords.Count
            load_generator_timing = [ordered]@{
                summed_monotonic_step_duration_seconds = $loadgenStepDurationSeconds
                wall_timestamp_span_seconds = $loadgenTimestampSpanSeconds
                timestamp_minus_monotonic_duration_seconds = $loadgenTimestampDiscrepancySeconds
            }
            successful_requests = [long](($loadgenRecords | Measure-Object -Property succeeded -Sum).Sum)
            failed_requests = [long](($loadgenRecords | Measure-Object -Property failed -Sum).Sum)
            timed_out_requests = [long](($loadgenRecords | Measure-Object -Property timed_out -Sum).Sum)
            measurement_start_replicas = $measurementStartReplicas
            manifest_status = if ($manifestData) { $manifestData.status } else { $null }
            settlement = $settlement
            expected_snapshot_count_method = "floor((measurement_end.elapsed_ms - measurement_start.elapsed_ms) / scaling_interval_ms) + 1; elapsed values use the scaler process monotonic clock"
            artifact_errors = @($artifactErrors)
            artifact_sha256 = $artifactHashes
            artifacts = @("$runId-manifest.json", "$runId-scaler.jsonl", "$runId-loadgen.jsonl", "$runId-run.json", "$runId-integrity.json")
        }
        [IO.File]::WriteAllText($summaryPath, ($summary | ConvertTo-Json -Depth 20), [Text.UTF8Encoding]::new($false))
        $copiedArtifacts += "$runId-summary.json"
        $copiedArtifacts += "$runId-integrity.json"
        $runStatus = if ($jobFailure) {
            "load_generator_failed"
        } elseif ($artifactErrors.Count -gt 0) {
            "artifact_collection_incomplete"
        } elseif (-not $manifestData -or $manifestData.status -ne "completed") {
            "experiment_incomplete"
        } elseif (-not $comparisonEligible) {
            "measurement_incomplete"
        } else {
            "completed"
        }
        $jobFailureText = if ($jobFailure) { $jobFailure.ToString() } else { $null }
        $versionOutput = Get-ToolOutput "kubectl" @("version", "-o", "json")
        $minikubeOutput = Get-ToolOutput "minikube" @("version")
        $dockerOutput = Get-ToolOutput "docker" @("version", "--format", "{{.Server.Version}}")
        $nodeOutput = Get-ToolOutput "kubectl" @("get", "nodes", "-o", "json")
        $deploymentOutput = Get-ToolOutput "kubectl" @("get", "deployment", "demo-app", "predictive-scaler", "--namespace", $Namespace, "-o", "yaml")
        $metadata = [ordered]@{
            schema_version = 1
            run_id = $runId
            repetition = $repetition
            run_order_index = $runIndex
            run_order_seed = $orderSeed
            controller = $controllerName
            feedback_weight = $reportedWeight
            trace = $TraceType
            trace_version = $traceVersion
            trace_hash = $traceHash
            trace_seed = $null
            trace_timing_seeded = $false
            status = $runStatus
            eligible_for_comparison = $comparisonEligible
            complete_snapshot_fraction = $completeSnapshotFraction
            minimum_complete_snapshot_fraction = 0.80
            settlement = $settlement
            job_failure = $jobFailureText
            artifact_errors = $artifactErrors
            target_url = $targetUrl
            initial_replicas = $InitialReplicas
            measurement_start_replicas = $measurementStartReplicas
            warmup_seconds = $WarmupSeconds
            step_duration_seconds = $StepDurationSeconds
            concurrency = 32
            request_queue_size = 64
            request_timeout = "10s"
            start_time_utc = $startedAt.ToString("o")
            measurement_start_utc = $measurementStart.ToString("o")
            end_time_utc = [DateTime]::UtcNow.ToString("o")
            summary = "$runId-summary.json"
            environment = @{
                kubectl = $versionOutput
                minikube = $minikubeOutput
                docker_server = $dockerOutput
                nodes_json = $nodeOutput
                pods_json = $podOutput
                deployments_yaml = $deploymentOutput
            }
            artifacts = $copiedArtifacts
        }
        $metadataJson = $metadata | ConvertTo-Json -Depth 20
        [IO.File]::WriteAllText(
            (Join-Path $OutputDirectory "$runId-run.json"),
            $metadataJson,
            [Text.UTF8Encoding]::new($false)
        )
        Write-MatchedExperimentIntegrityManifest `
            -OutputDirectory $OutputDirectory `
            -RunId $runId `
            -ArtifactNames @(@($copiedArtifacts | Where-Object { $_ -ne "$runId-integrity.json" }) + "$runId-run.json")
        Remove-Item -LiteralPath $jobFile -Force -ErrorAction SilentlyContinue

        $campaignOutcomes += [ordered]@{
            run_id = $runId
            repetition = $repetition
            controller = $controllerName
            feedback_weight = $reportedWeight
            status = $runStatus
            eligible_for_comparison = $comparisonEligible
            expected_measurement_snapshot_count = $expectedSnapshotCount
            observed_snapshot_count = $snapshotRecords.Count
            complete_snapshot_count = $completeSnapshots.Count
            complete_fraction_of_expected = $completeSnapshotFraction
            manifest_status = if ($manifestData) { $manifestData.status } else { $null }
            artifact_errors = @($artifactErrors)
            rejection_reason = if ($comparisonEligible) { $null } else {
                "status=$runStatus; manifest_status=$(if ($manifestData) { $manifestData.status } else { 'missing' }); settlement_status=$($settlement.status); complete_fraction_of_expected=$completeSnapshotFraction; artifact_errors=$($artifactErrors -join '; ')."
            }
        }
        if ($jobFailure) {
            Write-Warning "Preserved rejected run $runId ($runLabel): load-generator did not complete; partial raw records and failure details were saved. Continuing with the remaining randomized runs."
        }
        if ($artifactErrors.Count -gt 0) {
            Write-Warning "Preserved run $runId with incomplete artifact/trace records: $($artifactErrors -join ' '); continuing with the remaining randomized runs."
        }
        if ($runStatus -ne "completed") {
            Write-Warning "Preserved rejected run $runId ($runLabel): status=$runStatus, complete=$($completeSnapshots.Count)/expected=$expectedSnapshotCount ($completeSnapshotFraction), manifest_status=$($manifestData.status); continuing with the remaining randomized runs."
            continue
        }
        Write-Host "Completed run $runId ($runLabel)"
      }
    }
    $allCampaignOutcomes = @($preexistingRunOutcomes) + @($campaignOutcomes)
    $campaignSummary = [ordered]@{
        schema_version = 1
        trace = $TraceType
        repetitions = $Repetitions
        run_order_seed = $RunOrderSeed
        planned_runs = $FeedbackWeights.Count * $Repetitions
        recorded_runs = $allCampaignOutcomes.Count
        not_attempted_runs = [Math]::Max(0, $FeedbackWeights.Count * $Repetitions - $allCampaignOutcomes.Count)
        eligible_runs = @($allCampaignOutcomes | Where-Object { $_.eligible_for_comparison }).Count
        rejected_runs = @($allCampaignOutcomes | Where-Object { -not $_.eligible_for_comparison }).Count
        prior_runner_failures = @(
            Get-ChildItem -LiteralPath $OutputDirectory -Filter "*-runner-error.json" -File |
                ForEach-Object { Get-Content -LiteralPath $_.FullName -Raw | ConvertFrom-Json }
        )
        runs = $allCampaignOutcomes
    }
    Write-MatchedExperimentCampaignSummary `
        -Path (Join-Path $OutputDirectory "campaign-summary.json") `
        -Summary $campaignSummary
}
finally {
    $artifactCleanupError = $null
    if ($jobFile) {
        Remove-Item -LiteralPath $jobFile -Force -ErrorAction SilentlyContinue
    }
    if ($artifactPodName) {
        & kubectl delete pod $artifactPodName --namespace $Namespace --ignore-not-found=true --wait=true
        if ($LASTEXITCODE -ne 0) {
            $artifactCleanupError = "Failed to remove temporary artifact reader pod $artifactPodName."
        }
    }
    if ($artifactPodFile -and (Test-Path -LiteralPath $artifactPodFile)) {
        Remove-Item -LiteralPath $artifactPodFile -Force -ErrorAction SilentlyContinue
    }
    try {
        Stop-Scaler "campaign cleanup"
        Invoke-Kubectl @(
            "set", "env", "deployment/predictive-scaler", "--namespace", $Namespace,
            "EXPERIMENT_RUN_ID-", "PREDICTOR_MODE=adaptive_window",
            "HYBRID_FEEDBACK_WEIGHT=0.3", "WORKLOAD_TRACE=unspecified",
            "EXPERIMENT_WARMUP_SECONDS=0", "HYBRID_MODE=false",
            "LOADGEN_LOG_PATH=/var/lib/predictive-autoscaler/loadgen.jsonl"
        )
        Invoke-Kubectl @("scale", "deployment/demo-app", "--namespace", $Namespace, "--replicas=$InitialReplicas")
        Invoke-Kubectl @("rollout", "status", "deployment/demo-app", "--namespace", $Namespace, "--timeout=5m")
        Invoke-Kubectl @("scale", "deployment/predictive-scaler", "--namespace", $Namespace, "--replicas=1")
        Invoke-Kubectl @("rollout", "status", "deployment/predictive-scaler", "--namespace", $Namespace, "--timeout=5m")
    } finally {
        if ($null -ne $originalLocustReplicas) {
            Invoke-Kubectl @("scale", "deployment/locust-tester", "--namespace", $Namespace, "--replicas=$originalLocustReplicas")
            Invoke-Kubectl @("rollout", "status", "deployment/locust-tester", "--namespace", $Namespace, "--timeout=5m")
        }
    }
    if ($artifactCleanupError) {
        throw $artifactCleanupError
    }
}

Write-Host "Matched controller campaign complete. Local run records are in $OutputDirectory."
