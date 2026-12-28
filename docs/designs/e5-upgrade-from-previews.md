# E5: Check upgrades from every preview

[Brief](../paths/e5-upgrade-from-previews.md)

The release text says that upgrading from each earlier release keeps everything, but CI
only upgraded from 0.1.0.

- **One job for each start.** `scripts/smoke-upgrade.sh` already takes the release as its
  argument, so the job `upgrade` has a list of releases. They run at the same time, on
  computers of their own, so the check takes no longer than before.
- **All of them must pass.** One that fails doesn't stop the others, so a single run shows
  which releases are affected.
- **Which releases stay.** Every release that the release text names as a start. A new
  release joins the list with the next change after it is published. A preview leaves it
  when the text no longer names it; after 1.0.0 the full releases stay, and previews
  of a version go once that version is out.
- **What may differ.** Newer previews already had what 0.1.0 lacked, so the old exception
  for epics and sub-tasks hid them only after the upgrade. Now only what wasn't there before
  is left out: those issue types, and fields that joined an issue's screen. A lost, changed
  or reordered one still fails.
