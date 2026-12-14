# Share your score

Each review that has a score writes an image of it, `rosmarops-score.en.svg` (and one per language), in the reports folder next to `report.html`: `~/.rosmarops/reports/` on Windows and macOS, `~/RosmarOps/` on Linux.

## What it shows

The score, the class, the status (green, yellow or red), the RosmarOps version, the date of the review and rosmarops.com. Nothing else: no agent, server, project, user or machine name, no path and no finding. That is why it can be posted as it is.

## To post it

1. Open the report and, in block 1, click «Share your score». The image opens in your browser.
2. Save it, or copy it, and add it to your post. Some networks, such as X and LinkedIn, do not take SVG files: there, take a screenshot of the image, or save it as PNG with an image editor.

RosmarOps sends nothing: the image stays in your reports folder until the next review replaces it.

## For developers

- The image is drawn in `internal/report/share.go` from the catalog (`share.*` keys); the link is in block 1 (`renderR3Result` in `internal/report/html_r3.go`), shown only when the file exists.
- To add a value to the image, first ask the owner: the list is closed ([ADR 0058](../decisions/0058-share-your-score-image.md)).
- `tests/trust/no_identity_in_share_image_test.go` proves that no name from `testdata/sample-home` reaches it.
