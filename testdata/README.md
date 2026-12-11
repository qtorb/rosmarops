# Test data

`testdata/sample-home` is an invented computer: a user's folder with agents, projects and settings. The journey tests and `scripts/e2e/make-home.ps1` build their test computers from it with `tests/journeys/makehome`, which copies it as it is.

Its `.env` files, `projects/shop-api/.env` and `AppData/Local/hermes/.env`, hold only placeholders such as `__SAMPLE_OPENAI_KEY__`, never real keys. `makehome` replaces each placeholder with a fixed fake key, so the tests can check that RosmarOps finds a key and never shows it in full. Do not delete or rotate these files: the tests need them.

Do not add anything inside `sample-home`, this file included: whatever is there becomes part of every test computer.
