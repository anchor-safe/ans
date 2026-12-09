### 2026-12-09 — Log failed leader forwarding

- The forward middleware logs the target URL and error when a follower cannot
  reach the leader, instead of only returning `503`.

Card: leader-forward-address
