# winget: what's left to do

Goal: `winget install devinthemtn.katMusic` and `winget upgrade devinthemtn.katMusic` work, and every new release reaches winget without manual steps.

## Already built (in the working tree, not committed yet)

- **The installer closes a running katMusic** before replacing files, and the uninstaller does the same (`build/windows/nsis/katmusic.nsh`, macro `katmusic.closeRunning`). It asks the app to close normally, forces it after ~5 s, and stops with an error if it's still running after another ~5 s. It only touches the current user's katMusic and calls the system tools by full path. Tested on Windows: a silent install over a running katMusic upgraded it in 6 s.
  - `katmusic_assoc.nsh` was renamed to `katmusic.nsh`.
- **`scripts/winget-manifests.sh [tag]`** writes a release's three manifests into `bin/winget/manifests/d/devinthemtn/katMusic/<version>/`, laid out the way winget-pkgs keeps them. The v0.5.0 manifests passed `winget validate`.
- **A `winget` job in `.github/workflows/ci.yml`** runs after a tagged release (not for pre-release tags such as `v1.2.0-rc1`, which are now also marked as pre-releases on GitHub). It uses komac 2.17.2 (download pinned to that version and SHA-256 checked) to open the update PR to winget-pkgs. Without the `WINGET_TOKEN` secret it is skipped.
- **README:** a packaging note on the winget script and CI job. The user-facing winget instructions are held back until the package is accepted (step 5).

Package ID `devinthemtn.katMusic`, publisher "Thomas Koefod", per-user NSIS installer, silent with `/S`, `ProductCode: katMusic` (the uninstall key name).

## Still to do

1. **Commit and push** the changes above, and wait for CI to pass.
   - Cut a release with these changes first (e.g. v0.6.1), so the version submitted to winget already has the close-before-upgrade fix. Installers up to v0.6.0 don't close a running katMusic, so `winget upgrade` from them can fail while the app is open.

2. **Optional: test installing from the manifest on Windows.**
   - In an **admin** terminal: `winget settings --enable LocalManifestFiles`
   - Generate the manifests: `scripts/winget-manifests.sh v0.5.1` (or whichever tag)
   - In a normal terminal: `winget install --manifest <that folder>`, then check that `winget list katMusic` shows it.

3. **First submission to winget-pkgs** (new packages are added by hand once).
   - Fork https://github.com/microsoft/winget-pkgs to your account (`gh repo fork microsoft/winget-pkgs --clone=false`).
   - Put the generated folder at `manifests/d/devinthemtn/katMusic/<version>/` in a branch of the fork and open a PR titled `New package: devinthemtn.katMusic version <version>`.
   - Microsoft's bot asks you to accept their CLA in the PR: reply as it says.
   - Their checks install it in a sandbox. Approval usually takes a few days. The installer isn't signed, which is allowed, but a reviewer may ask questions.

4. **After the package is accepted: set up automatic updates.**
   - Create a **classic** GitHub token with the `public_repo` scope (Settings → Developer settings → Personal access tokens → Tokens (classic)). It must belong to the account that has the winget-pkgs fork.
   - Save it as the repository secret `WINGET_TOKEN` (repo Settings → Secrets and variables → Actions, or `gh secret set WINGET_TOKEN`).
   - From then on, pushing a `vX.Y.Z` tag opens the winget update PR by itself.

5. **Tell users about winget** (only once `winget search devinthemtn.katMusic` finds it):
   - README, under "Windows 10 / 11": a `winget install devinthemtn.katMusic` block before the manual steps, and "To update, run `winget upgrade devinthemtn.katMusic`, or install the new version over the old one."
   - `frontend/src/lib/views/SettingsView.svelte`, the "is available" notice: on Windows (`navigator.userAgent.includes("Windows")`), add ", or run winget upgrade devinthemtn.katMusic".

6. **Check the first automatic run.** The `winget` CI job has never run, because komac couldn't be run locally to try it. On the first release after step 4, check the job log and the PR it opens in winget-pkgs. The command is `komac update devinthemtn.katMusic --version <v> --urls <setup.exe url> --submit`, which reads the token from `GITHUB_TOKEN`.

## Left out on purpose

- **Code signing** (would stop the SmartScreen warning): it needs a paid certificate, e.g. Azure Trusted Signing at about $10/month.
