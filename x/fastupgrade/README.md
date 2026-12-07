# x/fastupgrade

Fast-tracks single-message software upgrades once gov's own tally would pass. This README contains the full operator contract.

The v12.0.0 upgrade enables the module with `timelock_blocks` 325, `postpone_blocks` 10, `poll_interval_blocks` 50, and one entry in `proposers`: `ethm1z4f0lx5t3mwxq9799nlefpz7v0s0t0eed7w3w8`, the account that submits the upgrade proposals on mainnet and testnet. A generic genesis has it disabled, with an empty `proposers` list: gov must also add a proposer before the fast path can start. An exported genesis keeps the exported params, including `enabled`, but holds no timer and no completed-upgrade markers. Neither chain can start the fast path until x/upgrade completes a real upgrade on it.

## What qualifies

A proposal is eligible when all of these hold:

- Its proposer is in `proposers`. With an empty list, no proposal is eligible.
- It has exactly one message, a `MsgSoftwareUpgrade`.
- The plan is valid for x/upgrade: a positive height that is not below the current height, no `time`, and no `upgraded_client_state`.
- The plan name is strict `vMAJOR.MINOR.PATCH`: digits only, no leading zeros, no suffix. When `allow_prereleases` is true (off by default, intended for devnet and testnet), a `-<prerelease>` tag is also accepted, such as `-rc.1` or `-beta.1`: dot-separated identifiers of letters, digits, and hyphens, where a numeric identifier has no leading zero.
- The plan has the same major version as the last completed upgrade and comes after it in release order. Compare the minor version first. Compare the patch version only when the minor versions match. If both match, a prerelease comes before its final release, and tags compare as in semver (`rc.2` before `rc.10`, `alpha` before `beta`). Patches normally replace the binary without an upgrade plan. The last completed upgrade is the one x/upgrade completed at the greatest height, not the highest version. Its name is read even if `allow_prereleases` is false, so a final release can follow its prerelease with the flag off.
- The plan name is not an upgrade that already ran.

Anything else, including a plan of another major version or one that is not after the last completed upgrade, uses stock governance.

Set the plan height as for a stock governance upgrade, after the proposal's voting deadline.

## Operator flow

1. Validators are required to run Cosmovisor for the fast path to work safely. Before voting, stage the target binary for Cosmovisor at `$DAEMON_HOME/cosmovisor/upgrades/<plan name>/bin/exrpd`, for example `cosmovisor/upgrades/v12.1.0/bin/exrpd`. The module intentionally relies on gov's own tally alone (with no extra bonded-stake threshold), so once enough votes pass gov's tally, Cosmovisor switches every node to the target binary on time at height H.
2. Vote with a normal `MsgVote`.
3. When no timer is running, EndBlock polls active proposals on every block whose height is a multiple of `poll_interval_blocks` (`block_height % poll_interval_blocks == 0`), newest proposal ID first. On the first poll block where gov's own tally would pass, the module starts a timer. The `fastupgrade_started` event and `exrpd q fastupgrade timer` give the upgrade height H, which is that poll block's height plus `timelock_blocks`. A proposal whose original plan height is below H-1 does not start a timer, because that height would be in the past at the final check.
4. Until H-1, any validator can change its vote. A No or NoWithVeto vote stops the fast path only if gov's own tally no longer passes at H-1.
5. At H-1 the module rechecks everything. If the checks pass, it rewrites the plan height to H and ends the vote. Gov executes the proposal in that same block, and the chain halts for the upgrade at H. If any check fails, the timer is dropped and the proposal continues under its normal deadline with its original plan. The proposal's own deadline always wins: a timer can start when that deadline comes before H-1, and it is then dropped in the block of the deadline. The module does not check that gov can execute the message. If execution fails, for example because `authority` is not the exact lower-case gov module address, the proposal ends as `PROPOSAL_STATUS_FAILED` after `fastupgrade_early_close`, no plan is scheduled, and the chain does not halt at H.
6. If the checks pass but another proposal ends in block H-1, the module does not close the vote. It moves H later by `postpone_blocks`, announces the new H with `fastupgrade_postponed`, and repeats step 5 at the new H-1.

## Queries and transactions

```bash
exrpd q fastupgrade params -o json   # {"params":{"enabled":true,"timelock_blocks":"325","postpone_blocks":"10","proposers":["ethm1..."],"poll_interval_blocks":"50"}}
exrpd q fastupgrade timer -o json    # {} with no timer, else {"timer":{"proposal_id":"N","upgrade_height":"H"}}
```

The CLI's JSON output omits fields with zero values, so `enabled` and `allow_prereleases` are absent when they are false. REST: `/xrplevm/fastupgrade/params`, `/xrplevm/fastupgrade/timer`.

Only gov can change params, through a `MsgUpdateParams` proposal. The module has no transaction command of its own. Create the proposal with `exrpd tx gov draft-proposal` and choose `/fastupgrade.MsgUpdateParams` as the message type, or write the JSON below. Submit it with `exrpd tx gov submit-proposal proposal.json --from <key> ...`. `authority` is the gov module address from `exrpd q auth module-account gov`:

```json
{
  "messages": [{
    "@type": "/fastupgrade.MsgUpdateParams",
    "authority": "<gov module address>",
    "params": {"enabled": true, "timelock_blocks": "325", "postpone_blocks": "10", "proposers": ["<proposer address>"], "poll_interval_blocks": "50", "allow_prereleases": false}
  }],
  "deposit": "<deposit>",
  "title": "Update fastupgrade params",
  "summary": "..."
}
```

`MsgUpdateParams` replaces the current params. It does not keep values from the previous params for fields you omit. If you omit `proposers` or supply an empty list, no proposal can use the fast path.

- `timelock_blocks` must be in [2, 100000].
- `postpone_blocks` must be in [1, 100000].
- `poll_interval_blocks` must be in [1, 100000].
- `allow_prereleases` defaults to `false`. To keep prerelease support enabled, set it to `true` in each update. If you omit it, the update sets it to `false`. A running timer for a prerelease then drops at H-1 with `not_eligible`. This setting does not affect how the last completed upgrade is read.
- `proposers` must hold at most 16 account addresses (`ethm1...`) in lower case, each one time.

A new `proposers` list or `allow_prereleases` value applies at the next check: a running timer that no longer qualifies is dropped at H-1 with `not_eligible`. A new timelock affects only timers started later. A new `postpone_blocks` applies at the next postponement. A new `poll_interval_blocks` applies from the next block when no timer is running. To turn the module off, set `enabled` to false; a running timer is dropped at the next block.

## Events

All events are emitted in EndBlock.

| Event | Attributes | Meaning |
| --- | --- | --- |
| `fastupgrade_started` | `proposal_id`, `plan_name`, `plan_info`, `upgrade_height` | Timer started; H announced. |
| `fastupgrade_dropped` | `proposal_id`, `upgrade_height`, `reason` | Timer ended without firing; stock gov continues. |
| `fastupgrade_postponed` | `proposal_id`, `upgrade_height` | Another proposal ended in block H-1; `upgrade_height` is the new H. |
| `fastupgrade_early_close` | `proposal_id`, `plan_name`, `upgrade_height` | Vote closed at H-1; gov executes the proposal in this block. |

Reasons:

| Reason | Meaning |
| --- | --- |
| `gov_tally_rejected` | Gov's tally no longer passes at H-1. |
| `natural_deadline` | The proposal's own deadline arrived before the vote closed early. The timer is dropped in the block of the deadline, and stock gov decides with the original height. If gov converts an expedited proposal to a regular one there, it deletes all votes: after new votes, a new timer can start at the next poll block in which gov's tally passes. |
| `not_eligible` | The proposal is no longer eligible: another upgrade completed during the timelock, the chain passed the plan's original height, gov removed the proposer from `proposers`, or gov disabled `allow_prereleases`. |
| `plan_pending` | Another upgrade plan is scheduled. |
| `disabled` | The module was disabled. |
| `not_voting` | The proposal is no longer in its voting period, for example because the proposer cancelled it. |
| `missed_window` | The H-1 check did not run. The timer never fires after its own H-1. |
| `internal_error` | EndBlock hit an internal error or a panic while a timer was running. The `fast upgrade end block failed` log has the error. |

After `fastupgrade_dropped` or a pending upgrade plan clearing, the module checks active proposals again automatically on the next poll block without requiring validators to vote again. Cancel any unwanted proposal that still passes gov's tally before unblocking the module or clearing a pending plan.

If EndBlock hits an internal error or a panic, it discards its own changes and logs `fast upgrade end block failed`. If a timer was running, it drops it with `fastupgrade_dropped` and reason `internal_error`. Without a timer it emits no event. Stock gov then decides the proposal.

Gov runs after this module in the same block. A proposal that gov executes in block H-1 can change gov's params, schedule an upgrade plan, or remove a validator after the module's check, so gov's own tally of an early-closed proposal could then fail. The module therefore postpones H when any other proposal ends in block H-1, and checks again at the new H-1. This can repeat until the proposal's own deadline, after which stock gov decides with the original plan.

Any account can cause a postponement with a proposal that ends in block H-1, including one that fails. A proposal submitted after the upgrade proposal cannot end sooner than gov's `expedited_voting_period` later, so it cannot postpone a final check that comes before that. The timelock is always much shorter than `expedited_voting_period`, because a fast path that takes as long as an expedited vote has no purpose. Vote soon after submission.

Logs, under `module=x/fastupgrade`: `fast upgrade timer started`, `fast upgrade timer dropped`, `fast upgrade timer postponed`, `fast upgrade vote closed early`, plus error logs `skipping undecodable active proposal` and `fast upgrade end block failed`.

## State

- Params: KV store `fastupgrade`. This is the only exported genesis state.
- Timer: KV store `fastupgrade`. At most one exists.

## Tests

```bash
GOWORK=off go test -tags=test ./x/fastupgrade/...
GOWORK=off go test -tags=test ./tests/integration -run 'TestIntegrationTestSuite/TestFastUpgrade'
```
