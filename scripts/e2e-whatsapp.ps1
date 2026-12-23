$ErrorActionPreference = 'Stop'
$base = 'http://127.0.0.1:3100'
$headers = @{ 'x-request-from' = 'internal' }

# 1. wait for the server
$ready = $false
for ($i = 0; $i -lt 90; $i++) {
    try {
        $r = Invoke-WebRequest "$base/api/v1/ping" -UseBasicParsing -TimeoutSec 3
        if ($r.StatusCode -eq 200) { $ready = $true; break }
    } catch { Start-Sleep -Seconds 2 }
}
if (-not $ready) { throw 'server did not become ready in time' }
'STEP 1 OK: server ready'

# 2. login
$session = New-Object Microsoft.PowerShell.Commands.WebRequestSession
$login = Invoke-RestMethod "$base/api/v1/auth/login" -Method Post -ContentType 'application/json' -Body (@{ email = 'admin@arus.local'; password = 'admin' } | ConvertTo-Json) -WebSession $session
"STEP 2 OK: login as $($login.user.email)"

# 3. create tenant
$tenant = Invoke-RestMethod "$base/api/v1/whatsapp/tenants" -Method Post -ContentType 'application/json' -Headers $headers -WebSession $session -Body (@{ name = 'E2E Toko'; phoneNumberId = 'pn-e2e'; chatflowId = 'cf-e2e'; monthlyQuota = 5 } | ConvertTo-Json)
"STEP 3 OK: tenant $($tenant.id)"

# 4. top up quota
$topped = Invoke-RestMethod "$base/api/v1/whatsapp/tenants/$($tenant.id)/topup" -Method Post -ContentType 'application/json' -Headers $headers -WebSession $session -Body (@{ amount = 3 } | ConvertTo-Json)
if ($topped.monthlyQuota -ne 8) { throw "topup failed: $($topped.monthlyQuota)" }
"STEP 4 OK: quota after topup = $($topped.monthlyQuota)"

# 5. quota status
$quota = Invoke-RestMethod "$base/api/v1/whatsapp/quota?chatflowId=cf-e2e" -Headers $headers -WebSession $session
"STEP 5 OK: quota used=$($quota.used) quota=$($quota.quota) exceeded=$($quota.exceeded)"

# 6. signed webhook
function Send-Webhook([string]$body) {
    $hmac = [System.Security.Cryptography.HMACSHA256]::new([System.Text.Encoding]::UTF8.GetBytes('e2e-secret'))
    $hex = ([System.BitConverter]::ToString($hmac.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($body))) -replace '-', '').ToLower()
    return Invoke-WebRequest "$base/api/v1/whatsapp/webhook" -Method Post -ContentType 'application/json' -Body $body -Headers @{ 'X-Hub-Signature-256' = "sha256=$hex" } -UseBasicParsing
}

$body1 = '{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"metadata":{"phone_number_id":"pn-e2e"},"messages":[{"from":"628111","id":"wamid.e2e1","type":"text","timestamp":"1700","text":{"body":"halo e2e"}}]}}]}]}'
$w1 = Send-Webhook $body1
"STEP 6 OK: webhook accepted ($($w1.StatusCode))"

# 6b. bad signature must be rejected
$rejected = $false
try { Invoke-WebRequest "$base/api/v1/whatsapp/webhook" -Method Post -ContentType 'application/json' -Body $body1 -Headers @{ 'X-Hub-Signature-256' = 'sha256=deadbeef' } -UseBasicParsing | Out-Null } catch { $rejected = $true }
if (-not $rejected) { throw 'bad signature was accepted' }
'STEP 6b OK: bad signature rejected'

# 7. inbound message recorded
Start-Sleep -Seconds 2
$messages = @(Invoke-RestMethod "$base/api/v1/whatsapp/messages?chatflowId=cf-e2e" -Headers $headers -WebSession $session)
$inbound = @($messages | Where-Object { $_.direction -eq 'inbound' })
if ($inbound.Count -lt 1) { throw 'inbound message not recorded' }
"STEP 7 OK: inbound recorded ($($inbound.Count)), first text: $($inbound[0].text)"

# 8. switch contact to human mode
$mode = Invoke-RestMethod "$base/api/v1/whatsapp/contacts/628111/state" -Method Put -ContentType 'application/json' -Headers $headers -WebSession $session -Body (@{ chatflowId = 'cf-e2e'; mode = 'human' } | ConvertTo-Json)
"STEP 8 OK: contact mode = $($mode.mode)"

# 9. second webhook must not produce an outbound reply
$body2 = '{"object":"whatsapp_business_account","entry":[{"changes":[{"value":{"metadata":{"phone_number_id":"pn-e2e"},"messages":[{"from":"628111","id":"wamid.e2e2","type":"text","timestamp":"1701","text":{"body":"halo lagi"}}]}}]}]}'
Send-Webhook $body2 | Out-Null
Start-Sleep -Seconds 2
$after = @(Invoke-RestMethod "$base/api/v1/whatsapp/messages?chatflowId=cf-e2e" -Headers $headers -WebSession $session)
$outbound = @($after | Where-Object { $_.direction -eq 'outbound' })
if ($outbound.Count -ne 0) { throw "bot replied while in human mode ($($outbound.Count) outbound)" }
"STEP 9 OK: no outbound while in human mode (inbound total $((@($after | Where-Object { $_.direction -eq 'inbound' })).Count))"

# 10. contact state round-trip
$state = Invoke-RestMethod "$base/api/v1/whatsapp/contacts/628111/state?chatflowId=cf-e2e" -Headers $headers -WebSession $session
"STEP 10 OK: state read back = $($state.mode)"

# 11. delete tenant
Invoke-RestMethod "$base/api/v1/whatsapp/tenants/$($tenant.id)" -Method Delete -Headers $headers -WebSession $session | Out-Null
'STEP 11 OK: tenant deleted'

'ALL E2E STEPS PASSED'
