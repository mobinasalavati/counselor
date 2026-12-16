# Counselor spotlight final code review

Independent, fresh-context, read-only reviewer: `gpt-6-luna`, reasoning `max`, `fork_turns=none`. The available model catalog changed during this task; `gpt-6.2-sol` was no longer selectable. No Astra model used.

Scope: new CounselorSpotlight and its counselor-only integrations, exact targets, manual progression, inert/focus cleanup, modal priority, hidden mounted tabs, missing/offscreen targets, mobile positioning and surrounding hit shielding. Student StepGuide unchanged. Design/review requirements were supplied to the reviewer.

Reviewer conclusion after the parent browser scroll fix: no Critical or Important findings. One Minor finding: step reconciliation only compared target identity and could retain stale body copy when the deadline settings disclosure changed. Fixed by including full step signature and comparing title/body/yieldOnClick; added a replay-after-disclosure regression.

Parent browser checks found and corrected the smooth-scroll arrival race, active-target disappearance, Shift+Tab wrap from heading and pointer clipping. Main-server scoped tests and lint/build gate precede publication; see task ledger/deployment notes for final results. No full suite, backend change or data mutation.
