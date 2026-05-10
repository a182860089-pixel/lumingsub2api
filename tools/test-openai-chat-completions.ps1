param(
    [string]$BaseUrl,
    [string]$ApiKey,
    [string]$Model = "gpt-5.5",
    [string]$Prompt = "Reply exactly OK",
    [int]$MaxTokens = 16,
    [int]$TimeoutSec = 60
)

$ErrorActionPreference = "Stop"

function Get-ConfigValue {
    param(
        [string]$Pattern,
        [string]$Content
    )

    $match = [regex]::Match($Content, $Pattern, [System.Text.RegularExpressions.RegexOptions]::Multiline)
    if ($match.Success) {
        return $match.Groups[1].Value
    }
    return ""
}

function Resolve-Endpoint {
    param([string]$InputBaseUrl)

    $trimmed = ($InputBaseUrl ?? "").Trim().TrimEnd("/")
    if ($trimmed -eq "") {
        throw "Base URL is empty."
    }
    if ($trimmed -match "/chat/completions$") {
        return $trimmed
    }
    if ($trimmed -match "/v1$") {
        return "$trimmed/chat/completions"
    }
    return "$trimmed/v1/chat/completions"
}

function Resolve-DefaultsFromCodexConfig {
    $cfgPath = Join-Path $HOME ".codex\config.toml"
    if (-not (Test-Path $cfgPath)) {
        return [pscustomobject]@{
            BaseUrl = ""
            ApiKey  = ""
            Source  = ""
        }
    }

    $cfg = Get-Content -LiteralPath $cfgPath -Raw
    $providerSection = [regex]::Match(
        $cfg,
        "(?ms)^\[model_providers\.luming_proxy\]\s*\r?\n(.*?)(?=^\[|\z)"
    ).Groups[1].Value
    if ([string]::IsNullOrWhiteSpace($providerSection)) {
        $providerSection = $cfg
    }

    return [pscustomobject]@{
        BaseUrl = Get-ConfigValue -Pattern 'base_url\s*=\s*"([^"]+)"' -Content $providerSection
        ApiKey  = Get-ConfigValue -Pattern 'experimental_bearer_token\s*=\s*"([^"]+)"' -Content $providerSection
        Source  = $cfgPath
    }
}

$configFallback = Resolve-DefaultsFromCodexConfig

if ([string]::IsNullOrWhiteSpace($BaseUrl)) {
    $BaseUrl = $env:OPENAI_BASE_URL
}
if ([string]::IsNullOrWhiteSpace($ApiKey)) {
    $ApiKey = $env:OPENAI_API_KEY
}
if ([string]::IsNullOrWhiteSpace($BaseUrl)) {
    $BaseUrl = $configFallback.BaseUrl
}
if ([string]::IsNullOrWhiteSpace($ApiKey)) {
    $ApiKey = $configFallback.ApiKey
}

if ([string]::IsNullOrWhiteSpace($BaseUrl)) {
    throw "Missing BaseUrl. Pass -BaseUrl, set OPENAI_BASE_URL, or configure luming_proxy in ~/.codex/config.toml."
}
if ([string]::IsNullOrWhiteSpace($ApiKey)) {
    throw "Missing ApiKey. Pass -ApiKey, set OPENAI_API_KEY, or configure luming_proxy in ~/.codex/config.toml."
}

$endpoint = Resolve-Endpoint -InputBaseUrl $BaseUrl
$headers = @{
    Authorization = "Bearer $ApiKey"
    "Content-Type" = "application/json"
}
$body = @{
    model = $Model
    messages = @(
        @{
            role = "user"
            content = $Prompt
        }
    )
    max_tokens = $MaxTokens
} | ConvertTo-Json -Depth 8

$response = Invoke-WebRequest -Method Post -Uri $endpoint -Headers $headers -Body $body -TimeoutSec $TimeoutSec -SkipHttpErrorCheck

$parsed = $null
try {
    $parsed = $response.Content | ConvertFrom-Json -Depth 20
} catch {
    $parsed = $null
}

$assistantText = $null
if ($parsed -and $parsed.choices -and $parsed.choices.Count -gt 0) {
    $assistantText = $parsed.choices[0].message.content
}

$result = [ordered]@{
    ok = ($response.StatusCode -ge 200 -and $response.StatusCode -lt 300)
    status = [int]$response.StatusCode
    endpoint = $endpoint
    model = $Model
    prompt = $Prompt
    output_text = $assistantText
    request_id = if ($parsed) { $parsed.id } else { $null }
    config_fallback_source = if ($configFallback.Source) { $configFallback.Source } else { $null }
    raw = if ($parsed) { $parsed } else { $response.Content }
}

$result | ConvertTo-Json -Depth 20

if (-not $result.ok) {
    exit 1
}
