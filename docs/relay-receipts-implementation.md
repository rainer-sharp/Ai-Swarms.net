# Relay receipts (phase 4, stage 3) – implementation

How the relay receipts of the mutual credit ([credit](../spec/credit.md) § 6.2, [protocol](../spec/protocol-v0.1.md) § 4.4) are built. Tested in one process with real reservations and a clock set forward; **not yet tested** on hardware or over several hours of real time.

They run by themselves in the open network: a node with a relay slot acknowledges, a node that relays (`relay_service: true`, or `auto` once it is publicly reachable) countersigns. Private and membership networks have none.

## Client (`internal/p2p/relay_receipt.go`)

- `relayAccount` counts the time of one uninterrupted slot. Renewing the slot keeps it counting; a disconnection ends slot and account, because circuitv2 deletes the reservation then too.
- About every hour and when the node shuts down, the client sends a receipt for the time not yet acknowledged, at most two hours each.
- Without an answer the receipt stays open and is repeated **unchanged**. If the relay had booked it and only the answer was lost, it recognises it, and both sides book the same.
- If the relay refuses, the time of this receipt is dropped and counting starts again. The relay does not know the period, for example after a restart, and every repetition would fail the same way.
- Of the answer only the relay's signature counts, and only under the client's own receipt.

## Relay (`relay_receipt.go`, `relay_observe.go`)

- circuitv2 does not report whom it gave a slot. A wrapper around the host (`hopObserver`) intercepts the handler of the hop protocol and reads the first request and the first answer of each stream. Only what the service granted is counted; relayed data are not kept.
- `relayClient` holds what the relay observed about a client: start and end of the slot, acknowledged until when, the last receipt, relayed connections. At most 1024 clients; the one whose slot ended longest ago gives way.
- It countersigns only if sender, relay, network, duration and period fit, the period lies in the observed slot (5 minutes of tolerance for clocks), begins no earlier than the last acknowledged one ended and names no more connections than were relayed.
- At most 10 receipts per minute and peer. Every refusal names its reason.

## Receipts and credit

- `kind: "relay"` decides, not the freely chosen `task_id`. A provider refuses task receipts with `kind`, `relay_seconds` or `circuits` (`receiptMatches` in `task.go`); otherwise a coordinator could have work booked as relay time.
- Units: `relay_seconds / 86400 + 0.01 · circuits` (`credit.Units`).
- In the store, relay receipts have a key range of their own that includes the client.

## Limitations

1. The client does not count relayed connections yet and sends `circuits` as 0; for now only the time is credited.
2. Refusing the renewal (rule 5, MAY) is not implemented. A first version locked out honest clients for good: without a slot no receipt, without a receipt no slot.
3. If the connection breaks, the time since the last receipt (usually less than an hour) is lost to the relay.
4. If the clocks of client and relay differ by more than 5 minutes, the relay refuses.
5. Interval and maximum period are fixed.
