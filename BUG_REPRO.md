Run:

`go test ./internal/quota -run '^TestPublic30Quota_ConcurrentAcquireRespectsLimit$' -v -count=1`

The command must execute TestPublic30Quota_ConcurrentAcquireRespectsLimit and currently fails on the task baseline.
