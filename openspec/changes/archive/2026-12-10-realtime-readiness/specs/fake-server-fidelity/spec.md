## ADDED Requirements

### Requirement: Realtime subscriptions are acknowledged like the platform
The fake server SHALL activate a realtime channel only when it sends the answer to its `/meta/subscribe`, after the delay set with `Realtime.SetSubscribeDelay` (0 by default) or the `--realtime-subscribe-delay` flag of c8y-fakeserver. A publication on the channel before the answer SHALL NOT be delivered to that subscriber. Unless `Realtime.RejectSubscriptions(false)` is set, a subscribe to `/alarms/`, `/alarmsWithChildren/`, `/events/`, `/managedobjects/`, `/measurements/` or `/operations/` with an id that is not `*` and not a stored managed object SHALL be answered with `successful: false`, without an error text and with empty data, as the platform answers; every other channel SHALL be accepted.

#### Scenario: Delay
- **WHEN** the delay is 150 ms, a client subscribes to `/operations/<agent id>`, and the test creates one operation 50 ms after the subscribe frame and one after the answer
- **THEN** the answer comes after at least 150 ms and only the second operation is delivered

#### Scenario: Rejection
- **WHEN** a client subscribes to `/operations/999999999999`, `/operations/not-an-id`, `/operations/*`, `/operations/<stored id>` and `/probe_nosuchchannel/1`
- **THEN** the first two answers have `successful: false` and no `error`, and the other three have `successful: true`

#### Scenario: Binary flag
- **WHEN** c8y-fakeserver starts with `--realtime-subscribe-delay 150ms`
- **THEN** a subscribe through the binary is answered after at least 150 ms
