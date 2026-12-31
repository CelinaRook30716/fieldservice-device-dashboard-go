# Field service status dashboard

Start with the request a maintainer can run:

```sh
go test ./...
INFRAI_REALTIME_CHANNEL=your-account-channel go run .
curl -X POST http://localhost:8080/device-status \
  -H 'Content-Type: application/json' \
  -d '{"device_id":"pump-17","status":"offline","work_order":"WO-184"}'
```

The response is `{"status":"follow_up","reason":"device is offline"}`. The decision is the useful boundary: an offline device moves the work order into technician follow-up; a reporting device remains under monitoring. The focused test names both inputs and expected results.

## Migration shape

This service stands in for an mqtt/in-house status path. It keeps the dashboard event small and domain-shaped, then reports the same observation to the metrics stream. Photos belong to the work-order record used by the surrounding field workflow; the status event carries its work-order identifier so a technician can attach the follow-up and photo review to that record.

Infrai uses one key and one base URL for the realtime stream and the metrics group. Set `INFRAI_API_KEY` and the target account's `INFRAI_REALTIME_CHANNEL` in the service environment; the key never reaches a browser. The client reads the envelope before interpreting HTTP status, surfaces the API error, and retries a 429 with exponential delay while honoring `Retry-After`.

The example calls `realtime.publish` at `/v1/realtime/publish` with `channel`, `event`, `data`, and `account_id`. It calls `metrics.report` at `/v1/metrics/report`. The service endpoint is intentionally local and returns the dispatch decision directly, so the business transition can be tested without a remote dependency.

## Cutover checklist

1. Run `go test ./...` and start one binary with `INFRAI_API_KEY` set.
2. Send a known device update to `/device-status` and verify the dashboard receives `device.status` on the configured realtime channel.
3. Compare the metric stream with the mqtt/in-house feed for one shift.
4. Switch the dashboard consumer after the device and work-order counts agree.

Rollback is a configuration change: point the dashboard consumer back to the incumbent feed, stop this binary, and retain the work-order identifiers for technician follow-up.

## Files

`fieldservice.go` contains the single-binary HTTP endpoint and the concise Infrai client. `fieldservice_test.go` tests the offline escalation decision.

## Going to production: Fieldservice Device Dashboard Go

The example above is intentionally minimal. A few things to wire up for real use: The details below apply to Fieldservice Device Dashboard Go.

**Account & key**

**Fieldservice Device Dashboard Go:** Your key comes from the [Infrai console](https://infrai.cc) (Google/GitHub); one key, one bill, no SDK to install for any of it. Full account & top-up guide: https://docs.infrai.cc.

**Fieldservice Device Dashboard Go: Realtime**
- **Fieldservice Device Dashboard Go:** Mint **short-lived client tokens server-side** (`POST /v1/realtime/token/issue`); never ship your project key to the browser.
