# Release Checklist (v1.0.0)

Follow these steps to build, verify, and publish **Savepoint v1.0.0**:

1. **Build the production binary**
   ```powershell
   cd C:\devtest\Savepoint
   go mod tidy
   wails build -platform windows/amd64
   ```
   Output: `build\bin\Savepoint.exe`

   *(Optional, if NSIS is installed)*:
   ```powershell
   wails build -platform windows/amd64 -nsis
   ```
   Output: `build\bin\Savepoint-amd64-installer.exe`

2. **Smoke test `build\bin\Savepoint.exe`**
   - Launches directly into the native window (no dev server), title `Savepoint`, status bar shows `Savepoint v1.0.0`.
   - Native Open dialog picks a repository folder.
   - Dogfood in `C:\devtest\Savepoint`: edit `README.md`, stage a hunk, create a savepoint, commit, undo the commit, and restore the savepoint.
   - *(Optional)* Test Git-missing screen by launching with a `PATH` that excludes Git.
   - Resize window down to `900×600` minimum and confirm panels scroll cleanly without overlap.

3. **Create GitHub repository and push `main`**
   - Create public repo `F0rS3c/Savepoint` on GitHub.
   ```powershell
   git add .
   git commit -m "Release Savepoint v1.0.0"
   git branch -M main
   git remote add origin https://github.com/F0rS3c/Savepoint.git
   git push -u origin main
   ```

4. **Create GitHub Release `v1.0.0`**
   - Tag `v1.0.0` on `main`.
   - Attach `build\bin\Savepoint.exe` (and the NSIS installer if built).
   - Paste the `v1.0.0` section from `CHANGELOG.md` into the release notes.

5. **Add screenshot to README**
   - Save a screenshot of the running app to `docs\screenshot.png`.
   - Commit and push `docs\screenshot.png` to `main`.
