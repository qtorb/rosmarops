# How to reserve the package names on npm and PyPI

The name `rosmarops` is reserved on npm and on PyPI with an empty version `0.0.0`, so that nobody else can publish a package under it. The two placeholders are in [`packaging/placeholder/`](../../packaging/placeholder/):

- `npm/`: `package.json` and a README. No `bin`, no dependencies, no install scripts: installing it runs nothing.
- `pypi/`: `pyproject.toml` and the same README. No modules and no packages: the wheel holds only its metadata.

Both READMEs say that the package only reserves the name and that RosmarOps is installed from https://rosmarops.com.

The owner publishes them by hand, once, from their own computer, with two-factor authentication. No workflow publishes them, and no token is ever kept in this repository, in a workflow or in a file inside the checkout.

The commands below are for PowerShell on Windows, run from the root of a checkout of `master`.

## 1. npm

1. Install Node.js (the LTS version from https://nodejs.org), which brings `npm`. Check it with `npm --version`.
2. If you have no npm account, create one at https://www.npmjs.com/signup and confirm the email address.
3. Turn on two-factor authentication: on npmjs.com, open your avatar, then **Account**, then **Two-Factor Authentication**, and choose **Authorization and writes**, so that every publish asks for a code. Use an authenticator app or a security key, and keep the recovery codes somewhere safe.
4. Sign in from the console:

   ```powershell
   npm login
   npm whoami
   ```

   `npm login` opens the browser to sign in; `npm whoami` prints your user name.
5. Look at what would be published, without publishing:

   ```powershell
   cd packaging\placeholder\npm
   npm pack --dry-run
   ```

   It must list exactly `README.md` and `package.json`, with the name `rosmarops` and the version `0.0.0`.
6. Publish:

   ```powershell
   npm publish --access public
   ```

   npm asks for the one-time code from your authenticator (or opens the browser for the security key). Enter it.
7. Check it: `npm view rosmarops` shows version `0.0.0`, and https://www.npmjs.com/package/rosmarops shows the README.
8. Go back to the root of the checkout: `cd ..\..\..`.

## 2. PyPI

1. Install Python 3 (https://www.python.org/downloads/). Check it with `py --version`.
2. If you have no PyPI account, create one at https://pypi.org/account/register/ and confirm the email address. PyPI requires two-factor authentication: under **Account settings**, add an authenticator app or a security key, and keep the recovery codes somewhere safe.
3. Create an API token for this one upload: under **Account settings**, then **API tokens**, then **Add API token**, with the scope **Entire account** (the project does not exist yet, so a token scoped to it cannot be chosen). Copy it; PyPI shows it only once. Do not save it in any file.
4. Build outside the checkout, so that nothing the build writes lands in the repository:

   ```powershell
   $work = Join-Path $env:TEMP "rosmarops-pypi"
   Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
   Copy-Item -Recurse packaging\placeholder\pypi $work
   py -m venv "$work\.venv"
   & "$work\.venv\Scripts\python.exe" -m pip install --upgrade build twine
   & "$work\.venv\Scripts\python.exe" -m build $work --outdir "$work\dist"
   & "$work\.venv\Scripts\python.exe" -m twine check "$work\dist\*"
   ```

   The build makes `rosmarops-0.0.0.tar.gz` and `rosmarops-0.0.0-py3-none-any.whl`, and `twine check` must say `PASSED` for both.
5. Upload:

   ```powershell
   & "$work\.venv\Scripts\python.exe" -m twine upload "$work\dist\*"
   ```

   When it asks, enter the API token: paste it at the prompt and press Enter. Do not pass it on the command line or put it in a `.pypirc` file.
6. Delete the token at once: under **Account settings**, then **API tokens**, remove the token you created in step 3. The name is reserved; the token is no longer needed.
7. Check it: https://pypi.org/project/rosmarops/ shows version `0.0.0` and the README.
8. Delete the work folder: `Remove-Item -Recurse -Force $work`.

## Later

- These placeholders are never published again with a higher version from here: a real package under these names would be a separate decision, with its own review of what it installs.
- If an account loses its second factor, use the recovery codes. Never turn two-factor authentication off to publish.
