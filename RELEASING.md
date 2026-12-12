# Releasing Cloudy Lite

Cloudy Lite ships Windows only. There is no auto-updater, no preview channel
and no macOS or Linux artifact to wait for.

1. Start from a clean `main` whose Test workflow passed on Windows.
2. Bump `version` in `mygo.json` and add the same version section at the top of
   `CHANGELOG.md`, in Chinese, describing what changed for listeners. The tag
   must be `v` followed by exactly that version, or the release workflow stops.
3. Commit the two files as the version, e.g. `1.6.0-lite.2`.
4. Push `main`, then tag the pushed commit:

   ```bash
   git push origin HEAD:main
   git tag "v<version>"
   git push origin "v<version>"
   ```

5. `.github/workflows/release.yml` builds the Windows amd64 and arm64
   installers and uploads them to a draft release. Wait for it to pass:

   ```bash
   gh run watch "$(gh run list --workflow release.yml -L1 --json databaseId -q '.[0].databaseId')" --exit-status
   ```

   The draft should contain
   `Cloudy-Lite-<version>-amd64-windows-setup.exe` and
   `Cloudy-Lite-<version>-arm64-windows-setup.exe`.

6. Publish by hand:

   ```bash
   gh release edit "v<version>" --draft=false --latest
   ```

7. Check the download page and install both architectures on Windows 10/11
   before announcing the release. There is no update feed to check: the app
   never updates itself.
