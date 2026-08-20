Run:

`go test ./internal/quota -run '^TestPublic2Quota_IdempotentRelease$' -v -count=1`

The command must execute TestPublic2Quota_IdempotentRelease and currently fails on the task baseline.
