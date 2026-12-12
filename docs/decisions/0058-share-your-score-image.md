# 0058. The score image («Share your score»)

Date: 2026-12-12

## Context

The score and the class live only inside the report, on the person's computer. Someone who wants to show their result on a social network has to take a screenshot, which can catch agent names, project names or paths. An image made for sharing, holding only the result, lets the person post it without showing anything about their computer.

## Decision

Signed by Albert on 2026-12-12 (BV-375). The texts are proposed in English and wait for his signature; the Spanish ones are his to write.

- **What is written:** every review that has a score writes `rosmarops-score.<lang>.svg`, one per language, in the reports folder next to `report.html`. It is 1200×630, the size social networks show in full.
- **What it shows, and nothing more:** the score the report shows first (out of 100), its class when it has one, the report status (green, yellow or red, as a coloured pill with its word), the RosmarOps version, the review's local date and `rosmarops.com`. Every value is a number, a fixed enum or a catalog text: nothing read from the computer is drawn. No agent, MCP server, project, machine or user name, no path and no finding. Any other value needs Albert's decision first.
- **Design:** the report's own font stack (`system-ui`, `-apple-system`, `Segoe UI`, `sans-serif`) and its light colour tokens. No embedded font, image or link: the only URL in the file is the SVG namespace.
- **The link:** the report's block 1 shows «Share your score» under the score, linking the image of its language, only when that file is there. The image is written before the pages.
- **Without a score** (no agent evaluated), no image is written, and the images of an earlier review are removed, so the report never links an old score.
- **Nothing is sent.** The program writes a file; posting it is the person's own action. There are no share buttons: X and LinkedIn take an image only from the person's own upload, so a prefilled link could not carry it.
- **SVG only, no PNG.** Drawing the text into a PNG needs a font rasteriser, which the standard library does not have; adding one is a new dependency. The browser that opens the SVG can save or copy it as a picture.

## Consequences

- The reports folder holds one more file per language. It stays within invariant 2 (the reports folder).
- `tests/trust/no_identity_in_share_image_test.go` builds the sample computer of `testdata/sample-home`, runs `init` and `run`, and fails if any folder or file name of that computer, any MCP server name in its settings, the home folder, the user name or the machine name appears in an image, or if the report does not link it.
- X and LinkedIn do not accept SVG uploads. Until there is a PNG, a person who wants to post it opens the image and saves or screenshots it. A PNG would need either a font rasteriser (a dependency) or the report's page converting the image in the browser; both are open.
