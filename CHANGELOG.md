# Changelog

## [1.103.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.102.3...v1.103.0) (2026-12-29)


### Features

* **agent:** escalate on repeated failure, show tool-call progress, remember notes ([#564](https://github.com/bluefunda/bluefunda-ai/issues/564)) ([d8c02af](https://github.com/bluefunda/bluefunda-ai/commit/d8c02affb011dce33d9bfe1641532bd4c0420cea))

## [1.102.3](https://github.com/bluefunda/bluefunda-ai/compare/v1.102.2...v1.102.3) (2026-12-24)


### Bug Fixes

* **agent:** summarise instead of dropping context, read before edit, stream watchdog, grounding rules ([#560](https://github.com/bluefunda/bluefunda-ai/issues/560)) ([fdee7ea](https://github.com/bluefunda/bluefunda-ai/commit/fdee7eabddcaa752cc08cea416905e745347f920))

## [1.102.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.102.1...v1.102.2) (2026-12-24)


### Bug Fixes

* **tui:** resume the real session with its history, wrap long input, steady menus, clean image pills ([#559](https://github.com/bluefunda/bluefunda-ai/issues/559)) ([fb2ac6c](https://github.com/bluefunda/bluefunda-ai/commit/fb2ac6ce492ed361c0be7441cc36f5d03bac2a4d))

## [1.102.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.102.0...v1.102.1) (2026-12-23)


### Bug Fixes

* **tui:** stop duplicated input boxes, hover an image pill to remove it, wait for Homebrew in bai update ([#557](https://github.com/bluefunda/bluefunda-ai/issues/557)) ([fba79f9](https://github.com/bluefunda/bluefunda-ai/commit/fba79f9b360b3e58992ec6c0baa8adeb00b294fb))

## [1.102.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.101.1...v1.102.0) (2026-12-23)


### Features

* **tui:** steer a running turn with queued messages, run slash commands on one Enter, pick menu items with the mouse ([#554](https://github.com/bluefunda/bluefunda-ai/issues/554)) ([760528a](https://github.com/bluefunda/bluefunda-ai/commit/760528ab557b25cd5b0e2d5d96b273b6d214a0f8))

## [1.101.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.101.0...v1.101.1) (2026-12-23)


### Bug Fixes

* **code:** ask before working outside the workspace, stop repeated tool failures, check the code before explaining it ([#553](https://github.com/bluefunda/bluefunda-ai/issues/553)) ([15cde85](https://github.com/bluefunda/bluefunda-ai/commit/15cde85780e60009fb7acd16cebcfa111c54981a))

## [1.101.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.100.0...v1.101.0) (2026-12-23)


### Features

* **tui:** colour thumbnails in image pills, and the input placeholder without a caret when unfocused ([#551](https://github.com/bluefunda/bluefunda-ai/issues/551)) ([dfbbc9b](https://github.com/bluefunda/bluefunda-ai/commit/dfbbc9ba0df59161922c34312d957bfc3fd6696e))

## [1.100.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.99.0...v1.100.0) (2026-12-23)


### Features

* **tui:** image pills in a row above the input, no marker text, Backspace removes ([#549](https://github.com/bluefunda/bluefunda-ai/issues/549)) ([3173e11](https://github.com/bluefunda/bluefunda-ai/commit/3173e1152b60e2536e635bb6aced35ce30f0031b))

## [1.99.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.98.0...v1.99.0) (2026-12-23)


### Features

* **tui:** show attached images as chips, and paste images with Cmd+V on macOS ([#547](https://github.com/bluefunda/bluefunda-ai/issues/547)) ([da2d2b4](https://github.com/bluefunda/bluefunda-ai/commit/da2d2b4102e16ec92b13cf0c01747bdcdcc51624))

## [1.98.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.97.1...v1.98.0) (2026-12-22)


### Features

* **agent:** bai agent "&lt;task&gt;" starts a run, like bai agent run ([#545](https://github.com/bluefunda/bluefunda-ai/issues/545)) ([5fc36b0](https://github.com/bluefunda/bluefunda-ai/commit/5fc36b0ded9047cfff9fdbe56a55b21382399cee))

## [1.97.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.97.0...v1.97.1) (2026-12-22)


### Bug Fixes

* **sessions:** keep tool calls in saved sessions and show earlier turns when resuming ([#543](https://github.com/bluefunda/bluefunda-ai/issues/543)) ([b5afc11](https://github.com/bluefunda/bluefunda-ai/commit/b5afc113d554340c31de83aa464b98c08a1536d7))

## [1.97.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.96.0...v1.97.0) (2026-12-22)


### Features

* **remote:** save normal sessions to the server and teleport them anywhere ([#541](https://github.com/bluefunda/bluefunda-ai/issues/541)) ([10319d2](https://github.com/bluefunda/bluefunda-ai/commit/10319d2eab91cb4a732f5e4a9067a6f706fec3a4))

## [1.96.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.95.1...v1.96.0) (2026-12-22)


### Features

* **code:** send images with a message (Ctrl+V paste, [@image](https://github.com/image), --image) ([#534](https://github.com/bluefunda/bluefunda-ai/issues/534)) ([a28a7d9](https://github.com/bluefunda/bluefunda-ai/commit/a28a7d92eda77feaa27c1e00f24ca5d0f4de961d))

## [1.95.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.95.0...v1.95.1) (2026-12-22)


### Bug Fixes

* **cli:** suggest the command for a typo instead of sending it to the model, and explain that bai agent needs a repo ([#538](https://github.com/bluefunda/bluefunda-ai/issues/538)) ([05d0d37](https://github.com/bluefunda/bluefunda-ai/commit/05d0d3735021fee1e9e3a8464cf65462fa4781f3))

## [1.95.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.94.1...v1.95.0) (2026-12-22)


### Features

* **requests:** open GitHub issues and link pull requests from the MCP server ([#536](https://github.com/bluefunda/bluefunda-ai/issues/536)) ([cafde56](https://github.com/bluefunda/bluefunda-ai/commit/cafde56784d0dc0bb486fdfeac5f3481420f162d))

## [1.94.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.94.0...v1.94.1) (2026-12-21)


### Bug Fixes

* **release:** let a re-run replace already-uploaded assets so it reaches the Homebrew tap ([#532](https://github.com/bluefunda/bluefunda-ai/issues/532)) ([73a69ad](https://github.com/bluefunda/bluefunda-ai/commit/73a69ad7ddf4f4d975bc9d98bf51fbcf32404e17))

## [1.94.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.93.0...v1.94.0) (2026-12-21)


### Features

* **code:** work across several repos in one session ([#530](https://github.com/bluefunda/bluefunda-ai/issues/530)) ([573bb38](https://github.com/bluefunda/bluefunda-ai/commit/573bb386cc5b72dcf093959fbb2e046b9c197acf))

## [1.93.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.92.1...v1.93.0) (2026-12-21)


### Features

* **code:** check PR CI, stay on the right branch and verify pushes before reporting ([#528](https://github.com/bluefunda/bluefunda-ai/issues/528)) ([f5d45c7](https://github.com/bluefunda/bluefunda-ai/commit/f5d45c704dd42f38c403da7a701b34acbc651b83))

## [1.92.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.92.0...v1.92.1) (2026-12-20)


### Bug Fixes

* **requests:** create change requests the way the web and mobile apps do ([0c90b17](https://github.com/bluefunda/bluefunda-ai/commit/0c90b171dd7e8e3b60c64f31f9675ab6995bad27))

## [1.92.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.91.0...v1.92.0) (2026-12-17)


### Features

* bai teleport resumes the remote run's conversation ([#521](https://github.com/bluefunda/bluefunda-ai/issues/521)) ([b161929](https://github.com/bluefunda/bluefunda-ai/commit/b1619291f4b37dbf40a01a4cc7de2ebdc2ed9039))

## [1.91.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.90.1...v1.91.0) (2026-12-17)


### Features

* bai --remote and bai teleport, like Claude Code's remote sessions ([#519](https://github.com/bluefunda/bluefunda-ai/issues/519)) ([e427968](https://github.com/bluefunda/bluefunda-ai/commit/e4279684971a5577b0a4d7040099393fa42f7761))

## [1.90.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.90.0...v1.90.1) (2026-12-12)


### Bug Fixes

* **security:** handle escaped quotes and blanks in env-prefix values ([#513](https://github.com/bluefunda/bluefunda-ai/issues/513)) ([81e3b81](https://github.com/bluefunda/bluefunda-ai/commit/81e3b815114f1432de88ed7ef37e586ca4b51d9b))

## [1.90.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.89.0...v1.90.0) (2026-12-12)


### Features

* **release:** publish bai and abaper to a Scoop bucket for Windows ([#510](https://github.com/bluefunda/bluefunda-ai/issues/510)) ([2a18ecd](https://github.com/bluefunda/bluefunda-ai/commit/2a18ecd99eaec1124d52bf8c80745c91429362e3))

## [1.89.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.88.1...v1.89.0) (2026-12-12)


### Features

* **tui:** code blocks as tinted panels, inline code in blue ([#506](https://github.com/bluefunda/bluefunda-ai/issues/506)) ([81d0b82](https://github.com/bluefunda/bluefunda-ai/commit/81d0b8205e2429c336cb5ddde6f865faef5ede6c))

## [1.88.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.88.0...v1.88.1) (2026-12-12)


### Bug Fixes

* **security:** match env-prefixed commands in permission rules ([#505](https://github.com/bluefunda/bluefunda-ai/issues/505)) ([2d454bb](https://github.com/bluefunda/bluefunda-ai/commit/2d454bbeafa693e7f6400518f013d9c8e1a50c76))

## [1.88.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.87.1...v1.88.0) (2026-12-12)


### Features

* **tools:** save oversized tool output to a file the model can read ([#503](https://github.com/bluefunda/bluefunda-ai/issues/503)) ([a9d565d](https://github.com/bluefunda/bluefunda-ai/commit/a9d565da5c6e714783c6cae5568326e358946d59))

## [1.87.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.87.0...v1.87.1) (2026-12-12)


### Bug Fixes

* **tui:** check cleanup errors for errcheck ([#501](https://github.com/bluefunda/bluefunda-ai/issues/501)) ([0b58949](https://github.com/bluefunda/bluefunda-ai/commit/0b589498d73e95ece678e1d93329e17b17014623))

## [1.87.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.86.0...v1.87.0) (2026-12-12)


### Features

* **rewind:** undo changes made by shell commands ([#497](https://github.com/bluefunda/bluefunda-ai/issues/497)) ([2f3b7a1](https://github.com/bluefunda/bluefunda-ai/commit/2f3b7a1c70c6059764f8bb296b942cbb606abc32))

## [1.86.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.85.1...v1.86.0) (2026-12-12)


### Features

* **tui:** edit diffs, light theme, history search, notifications and /btw ([#498](https://github.com/bluefunda/bluefunda-ai/issues/498)) ([350b053](https://github.com/bluefunda/bluefunda-ai/commit/350b053a4412ee9689b189c838eaaccc9eda6365))

## [1.85.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.85.0...v1.85.1) (2026-12-12)


### Bug Fixes

* **security:** limit subagent nesting depth ([#495](https://github.com/bluefunda/bluefunda-ai/issues/495)) ([ca4ae06](https://github.com/bluefunda/bluefunda-ai/commit/ca4ae0615f95c23fc5400399160135c2d8823589))

## [1.85.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.84.0...v1.85.0) (2026-12-11)


### Features

* **billing:** show the Org plan, its source and real limits ([#493](https://github.com/bluefunda/bluefunda-ai/issues/493)) ([d8952f0](https://github.com/bluefunda/bluefunda-ai/commit/d8952f0cca5139cad04296a0931574849b28d711))

## [1.84.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.83.1...v1.84.0) (2026-12-11)


### Features

* **requests:** add BlueRequests MCP server (bai requests mcp) ([#491](https://github.com/bluefunda/bluefunda-ai/issues/491)) ([c735c00](https://github.com/bluefunda/bluefunda-ai/commit/c735c00e76747a04a15096cfbb43eb12b9f871d6))

## [1.83.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.83.0...v1.83.1) (2026-12-11)


### Bug Fixes

* ship binaries built with Go 1.26.12 ([#489](https://github.com/bluefunda/bluefunda-ai/issues/489)) ([b61c43d](https://github.com/bluefunda/bluefunda-ai/commit/b61c43d71d31e7848c8c97dde705e684f50b07ea))

## [1.83.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.82.2...v1.83.0) (2026-12-11)


### Features

* **requests:** retire the breq binary; BlueRequests stays as bai requests ([#483](https://github.com/bluefunda/bluefunda-ai/issues/483)) ([a62b75a](https://github.com/bluefunda/bluefunda-ai/commit/a62b75aa27d19b061b1681d0dfe5a99cae03093e))

## [1.82.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.82.1...v1.82.2) (2026-12-04)


### Bug Fixes

* **tools:** trim spaces around file paths ([#475](https://github.com/bluefunda/bluefunda-ai/issues/475)) ([bb17617](https://github.com/bluefunda/bluefunda-ai/commit/bb17617bbd6439d1c45723246a660431a917252a))

## [1.82.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.82.0...v1.82.1) (2026-12-03)


### Bug Fixes

* **agent:** call the tool gpt-oss means when it adds a namespace ([#473](https://github.com/bluefunda/bluefunda-ai/issues/473)) ([abb828c](https://github.com/bluefunda/bluefunda-ai/commit/abb828cabae2f11bc43a9ce5b755c9f29ad243a5))

## [1.82.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.81.2...v1.82.0) (2026-12-03)


### Features

* **agent:** escalate to Claude only after both cheap models fail, interactively ([#471](https://github.com/bluefunda/bluefunda-ai/issues/471)) ([d0b1e38](https://github.com/bluefunda/bluefunda-ai/commit/d0b1e384a357861371a1145388a4aeda5a21cc67))

## [1.81.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.81.1...v1.81.2) (2026-12-03)


### Bug Fixes

* **agent:** fall back to Gemini Flash Lite, not Claude ([#469](https://github.com/bluefunda/bluefunda-ai/issues/469)) ([1b91b73](https://github.com/bluefunda/bluefunda-ai/commit/1b91b736447d56db717bba4dd186d7c9aa5c1eab))

## [1.81.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.81.0...v1.81.1) (2026-12-03)


### Performance Improvements

* **agent:** cheaper background runs; ask for a reply instead of failing silently ([#467](https://github.com/bluefunda/bluefunda-ai/issues/467)) ([c17109e](https://github.com/bluefunda/bluefunda-ai/commit/c17109ef815a37a795d8046d6b1c51c451e4088b))

## [1.81.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.80.3...v1.81.0) (2026-12-03)


### Features

* **cli:** ask_user tool shows a choice box ([#465](https://github.com/bluefunda/bluefunda-ai/issues/465)) ([87f5148](https://github.com/bluefunda/bluefunda-ai/commit/87f514826b7dcab7f8c8ebb2cdbc2d5590d4a315))
* **cli:** show when a used-up rate limit resets ([#464](https://github.com/bluefunda/bluefunda-ai/issues/464)) ([8c06c8d](https://github.com/bluefunda/bluefunda-ai/commit/8c06c8df404e42123a213eeb35cd294670ac8cd8))

## [1.80.3](https://github.com/bluefunda/bluefunda-ai/compare/v1.80.2...v1.80.3) (2026-12-03)


### Bug Fixes

* **cli:** show sub-cent budgets and name rate-limit windows correctly ([#462](https://github.com/bluefunda/bluefunda-ai/issues/462)) ([8e1a961](https://github.com/bluefunda/bluefunda-ai/commit/8e1a96151e58139fe8815ec2cbab579023f248e2))

## [1.80.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.80.1...v1.80.2) (2026-12-03)


### Bug Fixes

* **agent:** start background runs only from /agent ([#456](https://github.com/bluefunda/bluefunda-ai/issues/456)) ([0c03060](https://github.com/bluefunda/bluefunda-ai/commit/0c03060692da5d76c75f951cf42ef369392258c1))

## [1.80.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.80.0...v1.80.1) (2026-12-03)


### Performance Improvements

* **code:** fewer, cheaper agent steps; Groq by default ([#459](https://github.com/bluefunda/bluefunda-ai/issues/459)) ([7198e05](https://github.com/bluefunda/bluefunda-ai/commit/7198e0584fadfafffb1289ccf4593d7c0cb644d2))

## [1.80.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.79.2...v1.80.0) (2026-12-03)


### Features

* **runner:** background runs name their run so they're charged to its starter ([#457](https://github.com/bluefunda/bluefunda-ai/issues/457)) ([78980d1](https://github.com/bluefunda/bluefunda-ai/commit/78980d1f959453277c70c5a903fa18cd37225b38))

## [1.79.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.79.1...v1.79.2) (2026-12-02)


### Bug Fixes

* **agent:** clickable notice links, real errors, fail silent stops ([#454](https://github.com/bluefunda/bluefunda-ai/issues/454)) ([332c7fb](https://github.com/bluefunda/bluefunda-ai/commit/332c7fbb13c39c8659374e87cd53f7618d980f52))

## [1.79.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.79.0...v1.79.1) (2026-12-02)


### Bug Fixes

* **agent:** background runs always ask; empty /agent starts nothing ([#452](https://github.com/bluefunda/bluefunda-ai/issues/452)) ([e4f84bf](https://github.com/bluefunda/bluefunda-ai/commit/e4f84bf48bef9d8ad2bb8609e6659af5ad1072f0))

## [1.79.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.78.0...v1.79.0) (2026-12-02)


### Features

* **agent:** background runs from inside a bai session ([#450](https://github.com/bluefunda/bluefunda-ai/issues/450)) ([c69b6e4](https://github.com/bluefunda/bluefunda-ai/commit/c69b6e4d0cbf75b06ce8cc0fa9ff6f3ce50385c7))

## [1.78.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.77.0...v1.78.0) (2026-12-01)


### Features

* **github:** bai github connect and status ([#448](https://github.com/bluefunda/bluefunda-ai/issues/448)) ([0401cff](https://github.com/bluefunda/bluefunda-ai/commit/0401cffedf99e12babae378e4786035480d826fb))

## [1.77.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.76.0...v1.77.0) (2026-12-01)


### Features

* **runner:** download private Go modules before the agent starts ([#446](https://github.com/bluefunda/bluefunda-ai/issues/446)) ([e6858eb](https://github.com/bluefunda/bluefunda-ai/commit/e6858ebf84ba9d53c0a007b67b7fdaf00a8df471))

## [1.76.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.75.1...v1.76.0) (2026-12-01)


### Features

* **agent:** bai agent run, list, status and cancel ([#444](https://github.com/bluefunda/bluefunda-ai/issues/444)) ([3f9c2a5](https://github.com/bluefunda/bluefunda-ai/commit/3f9c2a5f425df2860a31ab6bc69551ffc8b8a112))

## [1.75.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.75.0...v1.75.1) (2026-12-01)


### Bug Fixes

* **runner:** drop scratch files instead of failing the run ([#442](https://github.com/bluefunda/bluefunda-ai/issues/442)) ([94ac789](https://github.com/bluefunda/bluefunda-ai/commit/94ac789eed6e6d602f729cc14f0133be9224a9c6))

## [1.75.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.74.0...v1.75.0) (2026-12-01)


### Features

* **runner:** continue a branch, measure coverage and push partial rounds ([#440](https://github.com/bluefunda/bluefunda-ai/issues/440)) ([7562e01](https://github.com/bluefunda/bluefunda-ai/commit/7562e01489deb786f706cd9b7b99f794a5835dc1))

## [1.74.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.73.3...v1.74.0) (2026-12-01)


### Features

* **agent:** wrap-up nudge for headless runs and clean PR replies ([#438](https://github.com/bluefunda/bluefunda-ai/issues/438)) ([58e290e](https://github.com/bluefunda/bluefunda-ai/commit/58e290eff9c2c7c0563e373fc1af61d006b2a06f))

## [1.73.3](https://github.com/bluefunda/bluefunda-ai/compare/v1.73.2...v1.73.3) (2026-12-01)


### Bug Fixes

* **runner:** clean agent summaries and stop half-done runs ([#436](https://github.com/bluefunda/bluefunda-ai/issues/436)) ([1a15f5b](https://github.com/bluefunda/bluefunda-ai/commit/1a15f5beae1bf31c747e0c604d42cf5a4554c16f))

## [1.73.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.73.1...v1.73.2) (2026-12-01)


### Bug Fixes

* **runner:** log each bai run and fail on unreadable output ([#434](https://github.com/bluefunda/bluefunda-ai/issues/434)) ([3200729](https://github.com/bluefunda/bluefunda-ai/commit/3200729b2c748386872e7df10444bcf82179afb8))

## [1.73.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.73.0...v1.73.1) (2026-12-01)


### Bug Fixes

* **runner:** sign bai in with BAI_TOKEN_COMMAND and fail runs where bai never ran ([#432](https://github.com/bluefunda/bluefunda-ai/issues/432)) ([a76bf8e](https://github.com/bluefunda/bluefunda-ai/commit/a76bf8e5800fbbe1515f0bc9b44ea7f19385cd9d))

## [1.73.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.72.0...v1.73.0) (2026-12-01)


### Features

* **runner:** bai-runner, the worker that runs background agent runs ([#430](https://github.com/bluefunda/bluefunda-ai/issues/430)) ([b678d10](https://github.com/bluefunda/bluefunda-ai/commit/b678d10c11f334d588c4d348771e8cdde00b302d))

## [1.72.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.71.0...v1.72.0) (2026-11-30)


### Features

* **tui:** Claude Code-style input, live status and clearer errors ([#428](https://github.com/bluefunda/bluefunda-ai/issues/428)) ([56d81ab](https://github.com/bluefunda/bluefunda-ai/commit/56d81abeae33899317f6a1658ad08ddbae3b25fe))

## [1.71.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.70.1...v1.71.0) (2026-11-25)


### Features

* **abap:** add RAP object types (ddls, srvd, srvb) and abap_delete tool ([#423](https://github.com/bluefunda/bluefunda-ai/issues/423)) ([7308460](https://github.com/bluefunda/bluefunda-ai/commit/73084608fb0883a15b02811c032d4ea8277b9e90))

## [1.70.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.70.0...v1.70.1) (2026-11-23)


### Bug Fixes

* **abaper:** serve requires per-request SAP credentials ([#418](https://github.com/bluefunda/bluefunda-ai/issues/418)) ([121a4c3](https://github.com/bluefunda/bluefunda-ai/commit/121a4c31f0c13a71befc78e83f69dc6071feeac3))

## [1.70.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.69.0...v1.70.0) (2026-11-23)


### Features

* **abaper:** read transport request contents ([#419](https://github.com/bluefunda/bluefunda-ai/issues/419)) ([3d4dba6](https://github.com/bluefunda/bluefunda-ai/commit/3d4dba60f3c3199adc62a070dd3267db5129497d))

## [1.69.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.68.0...v1.69.0) (2026-11-21)


### Features

* **tui:** Claude Code parity: scrollback, subagent types, checkpoints, skills, slash commands ([#415](https://github.com/bluefunda/bluefunda-ai/issues/415)) ([32e554a](https://github.com/bluefunda/bluefunda-ai/commit/32e554a7bc83a6a864ec491c41dfcc332722e4d6))

## [1.68.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.67.0...v1.68.0) (2026-11-20)


### Features

* **tui:** permission dialog with previews, collapsible thinking ([#413](https://github.com/bluefunda/bluefunda-ai/issues/413)) ([2fa6794](https://github.com/bluefunda/bluefunda-ai/commit/2fa6794077548a51ea60685939fa86eac25fc215))

## [1.67.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.66.0...v1.67.0) (2026-11-20)


### Features

* **hooks:** user-prompt-submit hook phase (block or add context to each prompt) ([#411](https://github.com/bluefunda/bluefunda-ai/issues/411)) ([73c205c](https://github.com/bluefunda/bluefunda-ai/commit/73c205c24d3535b9c34059e9413edee49adc345c))

## [1.66.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.65.0...v1.66.0) (2026-11-20)


### Features

* **code:** --allowed-tools / --disallowed-tools flags for per-run tool permissions ([#409](https://github.com/bluefunda/bluefunda-ai/issues/409)) ([29ab1b4](https://github.com/bluefunda/bluefunda-ai/commit/29ab1b454ff7831236873bc2a07cfbe3f05806d1))

## [1.65.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.64.1...v1.65.0) (2026-11-19)


### Features

* **tui:** collapse narration between tool calls, toggle with Ctrl+O ([#402](https://github.com/bluefunda/bluefunda-ai/issues/402)) ([abd5e65](https://github.com/bluefunda/bluefunda-ai/commit/abd5e65d6ea829dd0154626643e80a23e72bfac8))

## [1.64.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.64.0...v1.64.1) (2026-11-10)


### Bug Fixes

* **agent:** keep the assistant's replies in conversation history ([#394](https://github.com/bluefunda/bluefunda-ai/issues/394)) ([378beee](https://github.com/bluefunda/bluefunda-ai/commit/378beee0e3735c97adbdf43aa9a2208a91f0dcad))
* **requests:** use the bai sign-in and the individual realm only ([#395](https://github.com/bluefunda/bluefunda-ai/issues/395)) ([1ea4496](https://github.com/bluefunda/bluefunda-ai/commit/1ea449682d685c17d462c94dd0c0ff3c6bf50ccd))

## [1.64.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.63.1...v1.64.0) (2026-11-10)


### Features

* **abap:** `code -o stream-json` for editor integrations ([#389](https://github.com/bluefunda/bluefunda-ai/issues/389)) ([ea01400](https://github.com/bluefunda/bluefunda-ai/commit/ea014001a93bb4b19fc0388005ff28bdb041e6cb))

## [1.63.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.63.0...v1.63.1) (2026-11-10)


### Bug Fixes

* **abaper/rest:** return 502/504 when SAP is unreachable instead of 401 ([#388](https://github.com/bluefunda/bluefunda-ai/issues/388)) ([a901fd4](https://github.com/bluefunda/bluefunda-ai/commit/a901fd4f4dd0b977e766816d22ceeb2bc1fe5715))
* **abap:** report an expired session in status and check the gateway without a token ([#387](https://github.com/bluefunda/bluefunda-ai/issues/387)) ([672ab4f](https://github.com/bluefunda/bluefunda-ai/commit/672ab4fe3917735e46687826d7afeaaabf6bef89))

## [1.63.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.62.3...v1.63.0) (2026-11-10)


### Features

* **requests:** bai requests command group ([e343a1c](https://github.com/bluefunda/bluefunda-ai/commit/e343a1c66beb251894a447051ea83fe87ea1bd45))
* **requests:** bai requests command group ([#383](https://github.com/bluefunda/bluefunda-ai/issues/383)) ([28d163c](https://github.com/bluefunda/bluefunda-ai/commit/28d163c94a61a72a3a1092b42e98c91a5053cdab))


### Bug Fixes

* **breq:** release breq from bluefunda-ai ([#384](https://github.com/bluefunda/bluefunda-ai/issues/384)) ([cc9f529](https://github.com/bluefunda/bluefunda-ai/commit/cc9f5293ba4fec5b1eac95eec6ce4b4d4a5dd2dd))

## [1.62.3](https://github.com/bluefunda/bluefunda-ai/compare/v1.62.2...v1.62.3) (2026-11-10)


### Bug Fixes

* **abaper:** publish ghcr.io/bluefunda/abaper from this repo ([#372](https://github.com/bluefunda/bluefunda-ai/issues/372)) ([78cbcc3](https://github.com/bluefunda/bluefunda-ai/commit/78cbcc3b1a6aea4d4853be16d1c9779880e1f85f))

## [1.62.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.62.1...v1.62.2) (2026-11-10)


### Bug Fixes

* **abaper:** installer checksum check matches only the archive line ([#368](https://github.com/bluefunda/bluefunda-ai/issues/368)) ([0615f28](https://github.com/bluefunda/bluefunda-ai/commit/0615f28b2c86e2860f2f49e58f167ac65b537eb3))

## [1.62.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.62.0...v1.62.1) (2026-11-09)


### Bug Fixes

* **cli:** login help names the running binary and the real default realm ([#359](https://github.com/bluefunda/bluefunda-ai/issues/359)) ([2dc395b](https://github.com/bluefunda/bluefunda-ai/commit/2dc395b8c315e72d1c64e952f4b6eebcdee87e90))

## [1.62.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.61.0...v1.62.0) (2026-11-09)


### Features

* **sdk:** custom tools and injectable auth in sdk/agent ([#346](https://github.com/bluefunda/bluefunda-ai/issues/346)) ([34bab09](https://github.com/bluefunda/bluefunda-ai/commit/34bab093d03ce1a3bc218aba3dde7584f1840ca4))

## [1.61.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.60.0...v1.61.0) (2026-10-05)


### Features

* **cli:** proactively notify when a newer bai version is available ([#341](https://github.com/bluefunda/bluefunda-ai/issues/341)) ([637ca5b](https://github.com/bluefunda/bluefunda-ai/commit/637ca5b772bd43ee9c9dec33960d1f3276efc09d))

## [1.60.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.59.0...v1.60.0) (2026-10-05)


### Features

* **tui:** /retry to re-run the last prompt, with optional model switch ([#336](https://github.com/bluefunda/bluefunda-ai/issues/336)) ([08b3134](https://github.com/bluefunda/bluefunda-ai/commit/08b31345fd29eb094bf3ea8b54e399e406a4d2c6))

## [1.59.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.58.0...v1.59.0) (2026-10-05)


### Features

* **tui:** /copy for responses and code blocks ([#337](https://github.com/bluefunda/bluefunda-ai/issues/337)) ([9119a21](https://github.com/bluefunda/bluefunda-ai/commit/9119a2176412ed0c687c9cbce9a926ab08f25b65))

## [1.58.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.57.1...v1.58.0) (2026-10-05)


### Features

* **config:** opt-in persistent "always allow" with workspace trust gate ([#335](https://github.com/bluefunda/bluefunda-ai/issues/335)) ([8e0a484](https://github.com/bluefunda/bluefunda-ai/commit/8e0a48426e90c67c284cd78fbccf52012fe97969))

## [1.57.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.57.0...v1.57.1) (2026-10-04)


### Bug Fixes

* project config max_turns override broken after --max-turns default bump ([#329](https://github.com/bluefunda/bluefunda-ai/issues/329)) ([9dae1f8](https://github.com/bluefunda/bluefunda-ai/commit/9dae1f8cd14492a7d951cb42167e2ae519638c3c))

## [1.57.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.56.0...v1.57.0) (2026-10-01)


### Features

* **tools:** confine path-taking tools to the workspace root ([#323](https://github.com/bluefunda/bluefunda-ai/issues/323)) ([fa8dc90](https://github.com/bluefunda/bluefunda-ai/commit/fa8dc90fae6be7eb6d7e5b550899ea9869122134))

## [1.56.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.55.0...v1.56.0) (2026-10-01)


### Features

* **agent:** raise default --max-turns from 20 to 50 ([#321](https://github.com/bluefunda/bluefunda-ai/issues/321)) ([c725aa3](https://github.com/bluefunda/bluefunda-ai/commit/c725aa388e5d9bbcd5a90c7986a124d4d95caa17))

## [1.55.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.54.1...v1.55.0) (2026-10-01)


### Features

* **agent:** add plan mode — read-only tools until /plan allows changes ([#315](https://github.com/bluefunda/bluefunda-ai/issues/315)) ([6675930](https://github.com/bluefunda/bluefunda-ai/commit/6675930063b1952031d915d8c7419a6ade19d9ba))

## [1.54.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.54.0...v1.54.1) (2026-10-01)


### Bug Fixes

* edit_file/patch_file/edit_notebook silently bypass tool approval ([#313](https://github.com/bluefunda/bluefunda-ai/issues/313)) ([ad6d4fd](https://github.com/bluefunda/bluefunda-ai/commit/ad6d4fd32b233cd0869cbd6c82a37440d329b89a))

## [1.54.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.53.0...v1.54.0) (2026-10-01)


### Features

* **tui:** add /memory slash command to browse and prune persistent memory ([#311](https://github.com/bluefunda/bluefunda-ai/issues/311)) ([edfea80](https://github.com/bluefunda/bluefunda-ai/commit/edfea807d41c47b899faf6b89475a4f2de54f2b1))

## [1.53.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.52.0...v1.53.0) (2026-10-01)


### Features

* **cmd:** report local MCP server health in bai doctor ([#309](https://github.com/bluefunda/bluefunda-ai/issues/309)) ([4549483](https://github.com/bluefunda/bluefunda-ai/commit/45494833dc3b93b8768faaace57e438a82a9861d))

## [1.52.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.51.0...v1.52.0) (2026-10-01)


### Features

* **mcp:** add resources and prompts support ([#304](https://github.com/bluefunda/bluefunda-ai/issues/304)) ([a1d8a46](https://github.com/bluefunda/bluefunda-ai/commit/a1d8a4670df106b17518dcfef92bddb0e6ce0508))
* **mcp:** support selecting/removing multiple MCP server integrations ([#306](https://github.com/bluefunda/bluefunda-ai/issues/306)) ([08d7061](https://github.com/bluefunda/bluefunda-ai/commit/08d7061a90aec358f253eced745d2c5b89033a9c))

## [1.51.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.50.0...v1.51.0) (2026-10-01)


### Features

* **hooks:** add SessionStart, SessionEnd, Stop, and PreCompact lifecycle events ([#301](https://github.com/bluefunda/bluefunda-ai/issues/301)) ([6947464](https://github.com/bluefunda/bluefunda-ai/commit/694746476bdda7d40e5660f1266906d64b34f92d))

## [1.50.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.49.0...v1.50.0) (2026-10-01)


### Features

* **mcp:** add Streamable HTTP transport alongside stdio ([#298](https://github.com/bluefunda/bluefunda-ai/issues/298)) ([4337c5a](https://github.com/bluefunda/bluefunda-ai/commit/4337c5a4b2a8f11aa68493870364b5b9be290fe8))

## [1.49.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.48.0...v1.49.0) (2026-08-21)


### Features

* **agent:** scheduled/recurring agent runs ([#177](https://github.com/bluefunda/bluefunda-ai/issues/177) Phase 1, client-side) ([#282](https://github.com/bluefunda/bluefunda-ai/issues/282)) ([31b5e4d](https://github.com/bluefunda/bluefunda-ai/commit/31b5e4d4dc089d06eb52af66ea706138bf0f70a0))

## [1.48.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.47.0...v1.48.0) (2026-08-21)


### Features

* **config:** named backend profiles (dev/staging/prod) ([#280](https://github.com/bluefunda/bluefunda-ai/issues/280)) ([eff4b31](https://github.com/bluefunda/bluefunda-ai/commit/eff4b3167f3eaddfe27cbbc7286377c021aac08b))

## [1.47.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.46.0...v1.47.0) (2026-08-21)


### Features

* **agent:** user-level commands dir and $ARGUMENTS for custom slash commands ([#278](https://github.com/bluefunda/bluefunda-ai/issues/278)) ([004160d](https://github.com/bluefunda/bluefunda-ai/commit/004160d92c0044216ca1948b728ddd88ab93e386))

## [1.46.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.45.0...v1.46.0) (2026-08-20)


### Features

* **tools:** add read_notebook/edit_notebook for Jupyter .ipynb files ([#276](https://github.com/bluefunda/bluefunda-ai/issues/276)) ([a0e3b26](https://github.com/bluefunda/bluefunda-ai/commit/a0e3b26512509a556a61d588731b2c91bb2adede))

## [1.45.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.44.0...v1.45.0) (2026-08-20)


### Features

* **memory:** frontmatter metadata, active/superseded lifecycle, secret scan ([#274](https://github.com/bluefunda/bluefunda-ai/issues/274)) ([7b50e41](https://github.com/bluefunda/bluefunda-ai/commit/7b50e41b412f2b04a09b4714152af91e072ab42d))

## [1.44.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.43.2...v1.44.0) (2026-08-20)


### Features

* **cli:** add --no-color flag ([#271](https://github.com/bluefunda/bluefunda-ai/issues/271)) ([c6397c1](https://github.com/bluefunda/bluefunda-ai/commit/c6397c1438ed5bcf7156dafbe8beed833c756854))

## [1.43.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.43.1...v1.43.2) (2026-08-19)


### Bug Fixes

* anchor checksum grep in install.sh to avoid matching SBOM entry ([#262](https://github.com/bluefunda/bluefunda-ai/issues/262)) ([e7f7bf7](https://github.com/bluefunda/bluefunda-ai/commit/e7f7bf78641ea9113a2f1629c5f288b5634f54d8))

## [1.43.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.43.0...v1.43.1) (2026-08-01)


### Bug Fixes

* surface rate_limited chat events as errors instead of silent success ([#254](https://github.com/bluefunda/bluefunda-ai/issues/254)) ([c30ee38](https://github.com/bluefunda/bluefunda-ai/commit/c30ee38c04277727b3dbb585372d77f22801cc85))
* wire up /account in the bare bai / bai code TUI ([#255](https://github.com/bluefunda/bluefunda-ai/issues/255)) ([e87eea3](https://github.com/bluefunda/bluefunda-ai/commit/e87eea348f9c15c7ba880786af51b9e0a91de81c))

## [1.43.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.42.0...v1.43.0) (2026-07-26)


### Features

* **chat:** send local timezone in bai chat requests ([#249](https://github.com/bluefunda/bluefunda-ai/issues/249)) ([efe39c1](https://github.com/bluefunda/bluefunda-ai/commit/efe39c169b79f4ae88c05d73d9dcd476f2bf7458))

## [1.42.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.41.0...v1.42.0) (2026-07-26)


### Features

* **tips:** replace hash-bucketed interest vector with real topic counting ([#246](https://github.com/bluefunda/bluefunda-ai/issues/246)) ([60e6ec5](https://github.com/bluefunda/bluefunda-ai/commit/60e6ec5ea3c659faf97d5fd317d4316230d7ec60))

## [1.41.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.40.0...v1.41.0) (2026-07-25)


### Features

* **tips:** anti-annoyance budget, backoff, and retirement (Phase 4) ([#244](https://github.com/bluefunda/bluefunda-ai/issues/244)) ([68af890](https://github.com/bluefunda/bluefunda-ai/commit/68af8906dcbf7bf531a720c5edb1ac213e6cbdde))

## [1.40.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.39.0...v1.40.0) (2026-07-25)


### Features

* **tips:** selector, silence detection, and PostRun hook (Phase 3) ([#242](https://github.com/bluefunda/bluefunda-ai/issues/242)) ([572865e](https://github.com/bluefunda/bluefunda-ai/commit/572865eeb87c4e51134066d43a45a01a6309d4ad))

## [1.39.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.38.0...v1.39.0) (2026-07-25)


### Features

* **tips:** catalog client with signed-manifest fetch (Phase 2) ([#240](https://github.com/bluefunda/bluefunda-ai/issues/240)) ([2d2c319](https://github.com/bluefunda/bluefunda-ai/commit/2d2c319f61ff56ad9e92e985d9b5fc0088715dec))

## [1.38.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.37.0...v1.38.0) (2026-07-25)


### Features

* **tips:** local interest-signal collection (Phase 1) ([#238](https://github.com/bluefunda/bluefunda-ai/issues/238)) ([715429c](https://github.com/bluefunda/bluefunda-ai/commit/715429c48934453d7e8a83e38ec8f1447bddd71c))

## [1.37.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.36.1...v1.37.0) (2026-07-22)


### Features

* **memory:** persistent project and user memory ([#231](https://github.com/bluefunda/bluefunda-ai/issues/231)) ([fc1857f](https://github.com/bluefunda/bluefunda-ai/commit/fc1857f12a846d3cdbf60334645bcf8f8781c012))

## [1.36.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.36.0...v1.36.1) (2026-07-15)


### Bug Fixes

* **rate-limit:** show days in TUI reset time (e.g. 16d 14h not 398h) ([#228](https://github.com/bluefunda/bluefunda-ai/issues/228)) ([afd7d01](https://github.com/bluefunda/bluefunda-ai/commit/afd7d011e1084f31a2829febbf7f2d48d0793b3c))

## [1.36.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.35.3...v1.36.0) (2026-07-14)


### Features

* replace hourly usage row with RPM usage in rate-limit command and chat overlay ([#226](https://github.com/bluefunda/bluefunda-ai/issues/226)) ([cf7f002](https://github.com/bluefunda/bluefunda-ai/commit/cf7f002319d982f1d93170cd23c7cd2ae1e7b7fc))

## [1.35.3](https://github.com/bluefunda/bluefunda-ai/compare/v1.35.2...v1.35.3) (2026-07-08)


### Bug Fixes

* **code:** extract drainPrintStream for testable headless output formatting ([#223](https://github.com/bluefunda/bluefunda-ai/issues/223)) ([1523629](https://github.com/bluefunda/bluefunda-ai/commit/15236295f1e0a224dadead72af45fab58c313d86))

## [1.35.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.35.1...v1.35.2) (2026-07-08)


### Bug Fixes

* **tui:** sync thinkFilter with router — discard trailing think blocks to prevent duplicate response ([#218](https://github.com/bluefunda/bluefunda-ai/issues/218)) ([8a57938](https://github.com/bluefunda/bluefunda-ai/commit/8a5793820689825d4302e81096385a088736710f))

## [1.35.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.35.0...v1.35.1) (2026-07-08)


### Bug Fixes

* **sdk:** resolve model alias in RunLoop before sending to BFF ([#212](https://github.com/bluefunda/bluefunda-ai/issues/212)) ([c8467c3](https://github.com/bluefunda/bluefunda-ai/commit/c8467c33ef5f009d99dc9e5bae14d1bbee19b1d7))

## [1.35.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.34.1...v1.35.0) (2026-07-08)


### Features

* **tui:** model picker, update-check badge, /update slash command ([#210](https://github.com/bluefunda/bluefunda-ai/issues/210)) ([aaaba5d](https://github.com/bluefunda/bluefunda-ai/commit/aaaba5d1ffc1888c3ebf6c58fa54ea0971a3a93c))

## [1.34.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.34.0...v1.34.1) (2026-07-06)


### Bug Fixes

* change default realm from trm to individual" ([#205](https://github.com/bluefunda/bluefunda-ai/issues/205)) ([252d055](https://github.com/bluefunda/bluefunda-ai/commit/252d055e90f14a8047726c55710b5f728de4f162))

## [1.34.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.33.1...v1.34.0) (2026-06-29)


### Features

* **tui:** persistent viewport conversation, header version/folder, live input ([#201](https://github.com/bluefunda/bluefunda-ai/issues/201)) ([14f3fe1](https://github.com/bluefunda/bluefunda-ai/commit/14f3fe19f39432dc052923cdfc8cde2af0c5a14e))

## [1.33.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.33.0...v1.33.1) (2026-06-24)


### Bug Fixes

* **tui:** collapse inline block to input-only when idle ([#197](https://github.com/bluefunda/bluefunda-ai/issues/197)) ([ce49803](https://github.com/bluefunda/bluefunda-ai/commit/ce498038e1023f51f88dbee1afba3ebc1f5d8a09))

## [1.33.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.32.5...v1.33.0) (2026-06-24)


### Features

* **tui:** inline rendering — scroll-back, flicker-free, copy-paste, bracketed paste ([#194](https://github.com/bluefunda/bluefunda-ai/issues/194)) ([12ab236](https://github.com/bluefunda/bluefunda-ai/commit/12ab2364eb932ff8cc53cd502ece3f24817a448d))

## [1.32.5](https://github.com/bluefunda/bluefunda-ai/compare/v1.32.4...v1.32.5) (2026-06-24)


### Bug Fixes

* **agent:** catch Groq generic LLM error as context overflow; fix drop target ([#193](https://github.com/bluefunda/bluefunda-ai/issues/193)) ([456241c](https://github.com/bluefunda/bluefunda-ai/commit/456241c9a8572be7f493b083d1a307233405e238))

## [1.32.4](https://github.com/bluefunda/bluefunda-ai/compare/v1.32.3...v1.32.4) (2026-06-24)


### Bug Fixes

* **agent:** compact history summary as system role to prevent LLM error ([#191](https://github.com/bluefunda/bluefunda-ai/issues/191)) ([091f4ce](https://github.com/bluefunda/bluefunda-ai/commit/091f4cebe260fc09eb9b2096c480128c80052e45))

## [1.32.3](https://github.com/bluefunda/bluefunda-ai/compare/v1.32.2...v1.32.3) (2026-06-23)


### Bug Fixes

* **auth:** pre-flight token check before TUI launch ([#189](https://github.com/bluefunda/bluefunda-ai/issues/189)) ([8db9901](https://github.com/bluefunda/bluefunda-ai/commit/8db99016d30dbfe6c592221f9677e873710f39cf))

## [1.32.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.32.1...v1.32.2) (2026-06-23)


### Bug Fixes

* **agent:** stable chatID per session and auto-generate chat title ([#185](https://github.com/bluefunda/bluefunda-ai/issues/185)) ([f38eb97](https://github.com/bluefunda/bluefunda-ai/commit/f38eb9746127ac63d04e5373fab112a545579c05))

## [1.32.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.32.0...v1.32.1) (2026-06-23)


### Bug Fixes

* **agent:** recover from 413 Request Entity Too Large during compaction ([#180](https://github.com/bluefunda/bluefunda-ai/issues/180)) ([dfe07f6](https://github.com/bluefunda/bluefunda-ai/commit/dfe07f64546828cb1e9fe2e205136f902371b5dd))

## [1.32.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.31.1...v1.32.0) (2026-06-23)


### Features

* **agent:** multi-agent fan-out — Task tool spawning subagent processes ([#178](https://github.com/bluefunda/bluefunda-ai/issues/178)) ([93d392f](https://github.com/bluefunda/bluefunda-ai/commit/93d392f2ebe91c27970e4586891959d5757faa93))

## [1.31.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.31.0...v1.31.1) (2026-06-23)


### Bug Fixes

* **tui:** auto-expand input box and show char/line count ([#162](https://github.com/bluefunda/bluefunda-ai/issues/162)) ([61323a8](https://github.com/bluefunda/bluefunda-ai/commit/61323a874bc4565ae6ff323962bbf7ecde0498be))

## [1.31.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.30.0...v1.31.0) (2026-06-23)


### Features

* **agent:** budget controls — --max-budget-usd flag and BAI_MAX_BUDGET_USD env var ([#159](https://github.com/bluefunda/bluefunda-ai/issues/159)) ([6936c94](https://github.com/bluefunda/bluefunda-ai/commit/6936c94abfe3d158378a4341ad5abb9286e07804))

## [1.30.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.29.1...v1.30.0) (2026-06-23)


### Features

* **agent:** configurable context auto-compaction — estimateTokens, hard fallback, doctor check ([#156](https://github.com/bluefunda/bluefunda-ai/issues/156)) ([9cba556](https://github.com/bluefunda/bluefunda-ai/commit/9cba55688110ac916f090d33f4074e62c1ee1368))

## [1.29.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.29.0...v1.29.1) (2026-06-22)


### Bug Fixes

* **dist:** drop version from deb/rpm filenames for stable download URLs ([#152](https://github.com/bluefunda/bluefunda-ai/issues/152)) ([72769ae](https://github.com/bluefunda/bluefunda-ai/commit/72769ae84c0bc7836b9fcc029c42befcdd5e6e4b))

## [1.29.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.28.0...v1.29.0) (2026-06-22)


### Features

* **sessions:** export session history as Markdown or JSON ([#148](https://github.com/bluefunda/bluefunda-ai/issues/148)) ([43d5f48](https://github.com/bluefunda/bluefunda-ai/commit/43d5f48f9723722315880114022bfb08faf04a9c))

## [1.28.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.27.0...v1.28.0) (2026-06-22)


### Features

* **cmd:** improve bai doctor — 6 new environment checks ([#147](https://github.com/bluefunda/bluefunda-ai/issues/147)) ([7be0c28](https://github.com/bluefunda/bluefunda-ai/commit/7be0c2856334fbfb6a362f564c9ea2d1ee1598f6))

## [1.27.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.26.0...v1.27.0) (2026-06-22)


### Features

* **plugins:** add http executor type — REST endpoints as tools ([#146](https://github.com/bluefunda/bluefunda-ai/issues/146)) ([cd90816](https://github.com/bluefunda/bluefunda-ai/commit/cd9081658869fdf0e34e995609a1b5ce96be30e1))

## [1.26.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.25.0...v1.26.0) (2026-06-22)


### Features

* **tools:** plugin architecture — load external tools from manifest ([#139](https://github.com/bluefunda/bluefunda-ai/issues/139)) ([8b9cb23](https://github.com/bluefunda/bluefunda-ai/commit/8b9cb235bd0e6dc9ddcbabaf8080a8601702037f))

## [1.25.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.24.0...v1.25.0) (2026-06-22)


### Features

* **sdk:** embedded Go library — run bai agent loop in-process ([#137](https://github.com/bluefunda/bluefunda-ai/issues/137)) ([7e1d0ab](https://github.com/bluefunda/bluefunda-ai/commit/7e1d0abb394d4f4e13d32355c12f67f1aedc43a5))

## [1.24.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.23.0...v1.24.0) (2026-06-22)


### Features

* **agent:** worktree isolation — agent edits run in a temporary git worktree ([#135](https://github.com/bluefunda/bluefunda-ai/issues/135)) ([50c7a45](https://github.com/bluefunda/bluefunda-ai/commit/50c7a45c1971a5f3a6532a0c6bf6afe7b1394061))

## [1.23.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.22.0...v1.23.0) (2026-06-22)


### Features

* **crypto:** store tokens in OS keychain instead of encrypted config file ([#133](https://github.com/bluefunda/bluefunda-ai/issues/133)) ([c6cd36f](https://github.com/bluefunda/bluefunda-ai/commit/c6cd36f0c6acb44cca06b98b1bafedb92c10f839))

## [1.22.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.21.0...v1.22.0) (2026-06-22)


### Features

* **tools:** add patch_file tool for atomic multi-edit ([#131](https://github.com/bluefunda/bluefunda-ai/issues/131)) ([94123bd](https://github.com/bluefunda/bluefunda-ai/commit/94123bd4e01700555e6a7680e2c94fb1af0eb8b5))

## [1.21.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.20.2...v1.21.0) (2026-06-22)


### Features

* **config:** enforce permissions.allow/deny from .bai/settings.yaml ([#129](https://github.com/bluefunda/bluefunda-ai/issues/129)) ([63f1ba2](https://github.com/bluefunda/bluefunda-ai/commit/63f1ba28f83c08e68f993dc40db6223317d6ef31))

## [1.20.2](https://github.com/bluefunda/bluefunda-ai/compare/v1.20.1...v1.20.2) (2026-06-22)


### Bug Fixes

* **update:** bump go-update to v0.1.1, remove workaround ([#121](https://github.com/bluefunda/bluefunda-ai/issues/121)) ([f9286de](https://github.com/bluefunda/bluefunda-ai/commit/f9286de13762b2fa0073d4c3b18b9932e5e01ca2))

## [1.20.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.20.0...v1.20.1) (2026-06-22)


### Bug Fixes

* **update:** trust Homebrew tap + feat(docs): hero onboarding and env var fixes ([#119](https://github.com/bluefunda/bluefunda-ai/issues/119)) ([69058f9](https://github.com/bluefunda/bluefunda-ai/commit/69058f91a3fe79714ca1edad45dcb6f390fa0e2d))

## [1.20.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.19.1...v1.20.0) (2026-06-22)


### Features

* **crypto,sdk:** add token encryption at rest and Go SDK client ([#117](https://github.com/bluefunda/bluefunda-ai/issues/117)) ([6d5ffd3](https://github.com/bluefunda/bluefunda-ai/commit/6d5ffd339c01060fd61d6ce933b88165e6961f13))

## [1.19.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.19.0...v1.19.1) (2026-06-22)


### Bug Fixes

* **tui:** Ctrl+C cancels current turn instead of quitting ([#115](https://github.com/bluefunda/bluefunda-ai/issues/115)) ([ed31958](https://github.com/bluefunda/bluefunda-ai/commit/ed31958db028d42b2319663f24be4321fce45393))

## [1.19.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.18.0...v1.19.0) (2026-06-22)


### Features

* **test:** add coverage increase plan under docs/ ([#112](https://github.com/bluefunda/bluefunda-ai/issues/112)) ([cec1f5e](https://github.com/bluefunda/bluefunda-ai/commit/cec1f5e561941960eca60368ebfa0bde4e6a35f7))

## [1.18.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.17.0...v1.18.0) (2026-06-22)


### Features

* **tui:** show token count in header ([#111](https://github.com/bluefunda/bluefunda-ai/issues/111)) ([dd48c06](https://github.com/bluefunda/bluefunda-ai/commit/dd48c068da723fa9dc24caf49a1ce6918b930f00))

## [1.17.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.16.0...v1.17.0) (2026-06-21)


### Features

* **cmd:** merge bai and bai code into a single bai command ([#108](https://github.com/bluefunda/bluefunda-ai/issues/108)) ([#109](https://github.com/bluefunda/bluefunda-ai/issues/109)) ([f3f3c9e](https://github.com/bluefunda/bluefunda-ai/commit/f3f3c9e8b4ba3a1f048f1ef45e87f264c7b23fe6))

## [1.16.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.15.0...v1.16.0) (2026-06-21)


### Features

* **cmd:** model aliases — auto/fast/think, default auto ([#104](https://github.com/bluefunda/bluefunda-ai/issues/104)) ([#105](https://github.com/bluefunda/bluefunda-ai/issues/105)) ([0aecc34](https://github.com/bluefunda/bluefunda-ai/commit/0aecc34bece1801fd7fce723b318cce62372d84c))

## [1.15.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.14.0...v1.15.0) (2026-06-21)


### Features

* **cmd:** context auto-compaction in bai code agentic loop ([#101](https://github.com/bluefunda/bluefunda-ai/issues/101)) ([b892d51](https://github.com/bluefunda/bluefunda-ai/commit/b892d51de7e59715056fa7850bcbeafcd7867cac))

## [1.14.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.13.1...v1.14.0) (2026-06-21)


### Features

* **tui:** track cumulative token usage from stream_end events ([#99](https://github.com/bluefunda/bluefunda-ai/issues/99)) ([6e5c442](https://github.com/bluefunda/bluefunda-ai/commit/6e5c4420f5c5cbce0d428f55ce3ff8ddd1a30dea))

## [1.13.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.13.0...v1.13.1) (2026-06-21)


### Bug Fixes

* **cmd:** add version guard to cliCodePayload ([#84](https://github.com/bluefunda/bluefunda-ai/issues/84)) ([#97](https://github.com/bluefunda/bluefunda-ai/issues/97)) ([4f60a6f](https://github.com/bluefunda/bluefunda-ai/commit/4f60a6fd19af2195a97adeb43d001443fc222ea3))

## [1.13.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.12.1...v1.13.0) (2026-06-21)


### Features

* **ux:** --continue flag, shell completion, sessions view, rg check, /tools update ([#95](https://github.com/bluefunda/bluefunda-ai/issues/95)) ([6f53324](https://github.com/bluefunda/bluefunda-ai/commit/6f53324630d12c5347edaab3716d29fa98cfb80e))
* **ux:** --version flag, custom slash commands, parallel tools, WebFetch/WebSearch ([#93](https://github.com/bluefunda/bluefunda-ai/issues/93)) ([fd875ec](https://github.com/bluefunda/bluefunda-ai/commit/fd875ecf2f33c7000c851f6f31bcfde4f96572ba))


### Bug Fixes

* **lint:** QF1012 WriteString+Sprintf→Fprintf; QF1001 De Morgan's law ([#96](https://github.com/bluefunda/bluefunda-ai/issues/96)) ([20d8994](https://github.com/bluefunda/bluefunda-ai/commit/20d8994e4a5bcfff1cce343806ab2db8ad8ca283))

## [1.12.1](https://github.com/bluefunda/bluefunda-ai/compare/v1.12.0...v1.12.1) (2026-06-21)


### Bug Fixes

* **docker:** install git in builder stage; bump base image to golang:1.26 ([#91](https://github.com/bluefunda/bluefunda-ai/issues/91)) ([66ae177](https://github.com/bluefunda/bluefunda-ai/commit/66ae177a45a4307615e1eff96565837072f3622f))

## [1.12.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.11.0...v1.12.0) (2026-06-21)


### Features

* **code:** sprint 1 parity improvements — search, context, config, UX ([#86](https://github.com/bluefunda/bluefunda-ai/issues/86)) ([cd50cdb](https://github.com/bluefunda/bluefunda-ai/commit/cd50cdb2744f03da60cd13821ce7fd873965a223))
* **code:** sprint 2 — edit_file, sessions, hooks, audit, rate-limit backoff, headless mode ([#88](https://github.com/bluefunda/bluefunda-ai/issues/88)) ([157742a](https://github.com/bluefunda/bluefunda-ai/commit/157742ae50f732129d066be87dc9c43e9bf88311))
* **init,mcp:** bai init scaffold and local MCP client (stdio transport) ([#90](https://github.com/bluefunda/bluefunda-ai/issues/90)) ([d246715](https://github.com/bluefunda/bluefunda-ai/commit/d2467153469cf29af4ea918f922eda1d2f246859))


### Bug Fixes

* **lint:** add blank-identifier assignments for unchecked file-op error returns ([#89](https://github.com/bluefunda/bluefunda-ai/issues/89)) ([bbd9f5c](https://github.com/bluefunda/bluefunda-ai/commit/bbd9f5c4e9c600f1f005727543d66e94347a11a2))

## [1.11.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.10.0...v1.11.0) (2026-06-20)


### Features

* **update:** add `bai update` self-update command ([#65](https://github.com/bluefunda/bluefunda-ai/issues/65)) ([921ecda](https://github.com/bluefunda/bluefunda-ai/commit/921ecda4dbc06d1b63464440c2e7046fda8c05da))


### Bug Fixes

* **deps:** bump go to 1.25.11 to resolve GO-2026-5039 and GO-2026-5037 ([#67](https://github.com/bluefunda/bluefunda-ai/issues/67)) ([c8b699b](https://github.com/bluefunda/bluefunda-ai/commit/c8b699b00111921d2b037b45b8289e90476c90e0))

## [1.10.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.9.0...v1.10.0) (2026-05-23)


### Features

* bai v2.0.0 — AI-first CLI redesign ([#55](https://github.com/bluefunda/bluefunda-ai/issues/55)) ([33b2b4b](https://github.com/bluefunda/bluefunda-ai/commit/33b2b4b3468ca1b2eb6e10635c052bdf69331e5e))


### Bug Fixes

* resolve lint and govulncheck CI failures ([#58](https://github.com/bluefunda/bluefunda-ai/issues/58)) ([8112266](https://github.com/bluefunda/bluefunda-ai/commit/8112266932fdd2f5285168160ec848caffff7315))

## [1.9.0](https://github.com/bluefunda/bluefunda-ai/compare/v1.8.0...v1.9.0) (2026-05-23)


### Features

* rebrand cai-cli to BlueFunda AI (bai) ([#53](https://github.com/bluefunda/bluefunda-ai/issues/53)) ([604f24e](https://github.com/bluefunda/bluefunda-ai/commit/604f24ec308a971fbdb9b4666dbd9a3ac7c45679))

## [1.8.0](https://github.com/bluefunda/cai-cli/compare/v1.7.0...v1.8.0) (2026-05-22)


### Features

* replace REPL with full BubbleTea TUI ([#51](https://github.com/bluefunda/cai-cli/issues/51)) ([8478df6](https://github.com/bluefunda/cai-cli/commit/8478df6e03d41a865dbfae5bbe5752f52af743ee))

## [1.7.0](https://github.com/bluefunda/cai-cli/compare/v1.6.1...v1.7.0) (2026-05-20)


### Features

* enhance CLI stream rendering with tool visibility and spinner ([8f06524](https://github.com/bluefunda/cai-cli/commit/8f065245b3a5079360c154f355088b7f4d12deb3))

## [1.6.1](https://github.com/bluefunda/cai-cli/compare/v1.6.0...v1.6.1) (2026-05-13)


### Bug Fixes

* add workflow_dispatch and remove homebrew-patch job ([#43](https://github.com/bluefunda/cai-cli/issues/43)) ([024b4c1](https://github.com/bluefunda/cai-cli/commit/024b4c1a7d5a9edabcfddfb70dd0a312ca87e2ca))

## [1.6.0](https://github.com/bluefunda/cai-cli/compare/v1.5.1...v1.6.0) (2026-05-13)


### Features

* add macOS code signing and notarization ([#41](https://github.com/bluefunda/cai-cli/issues/41)) ([1a78714](https://github.com/bluefunda/cai-cli/commit/1a78714891731675174cf3af3d89420a14058b56))

## [1.5.1](https://github.com/bluefunda/cai-cli/compare/v1.5.0...v1.5.1) (2026-05-13)


### Bug Fixes

* encode local_tools and history in Prompt for ai code command ([#39](https://github.com/bluefunda/cai-cli/issues/39)) ([0cc1a00](https://github.com/bluefunda/cai-cli/commit/0cc1a0014298fe7470704aaa1c0ab6b3bd219d68))

## [1.5.0](https://github.com/bluefunda/cai-cli/compare/v1.4.0...v1.5.0) (2026-05-12)


### Features

* add ai code command with local filesystem agentic loop ([#36](https://github.com/bluefunda/cai-cli/issues/36)) ([7356abb](https://github.com/bluefunda/cai-cli/commit/7356abb6b439b7876cdbf0b62629c7237aef59f6))

## [1.4.0](https://github.com/bluefunda/cai-cli/compare/v1.3.3...v1.4.0) (2026-04-24)


### Features

* add Docker image publishing to Docker Hub and ghcr.io ([#33](https://github.com/bluefunda/cai-cli/issues/33)) ([4603477](https://github.com/bluefunda/cai-cli/commit/4603477ba286866773266079054e3dd471650e01))


### Bug Fixes

* use DOCKER_USERNAME/DOCKER_PASSWORD org secrets for Docker Hub ([#35](https://github.com/bluefunda/cai-cli/issues/35)) ([ca34a55](https://github.com/bluefunda/cai-cli/commit/ca34a5533af92a58c6ee94ba4dea0bfd1eca82c7))

## [1.3.3](https://github.com/bluefunda/cai-cli/compare/v1.3.2...v1.3.3) (2026-04-23)


### Bug Fixes

* align HOMEBREW_TAP_TOKEN env var name with reusable workflow ([#31](https://github.com/bluefunda/cai-cli/issues/31)) ([138fb4d](https://github.com/bluefunda/cai-cli/commit/138fb4dd540bf471b0f8f75398256ea656346943))

## [1.3.2](https://github.com/bluefunda/cai-cli/compare/v1.3.1...v1.3.2) (2026-04-23)


### Bug Fixes

* use GITHUB_TOKEN instead of GH_PAT in homebrew-patch job ([#29](https://github.com/bluefunda/cai-cli/issues/29)) ([a2839e5](https://github.com/bluefunda/cai-cli/commit/a2839e59a457f48b09166fced14d2306a70c8eca))

## [1.3.1](https://github.com/bluefunda/cai-cli/compare/v1.3.0...v1.3.1) (2026-04-23)


### Bug Fixes

* remove deprecated brews key, use homebrew_casks only ([#27](https://github.com/bluefunda/cai-cli/issues/27)) ([a0604b7](https://github.com/bluefunda/cai-cli/commit/a0604b787952b90bfedcbbc5bd8c14dc086f3cfa))

## [1.3.0](https://github.com/bluefunda/cai-cli/compare/v1.2.3...v1.3.0) (2026-04-21)


### Features

* add Homebrew Formula for Linux and macOS install ([#23](https://github.com/bluefunda/cai-cli/issues/23)) ([1e47a18](https://github.com/bluefunda/cai-cli/commit/1e47a18a68485ea53ce6033bbad957a358291f9d))
* add install.sh for one-line installation ([#26](https://github.com/bluefunda/cai-cli/issues/26)) ([22d6fb1](https://github.com/bluefunda/cai-cli/commit/22d6fb13cf03f95014a849bef0ba5873363fe3c0))

## [1.2.3](https://github.com/bluefunda/cai-cli/compare/v1.2.2...v1.2.3) (2026-03-10)


### Bug Fixes

* handle unclosed &lt;think&gt; tags in streaming filter (Sarvam) ([#18](https://github.com/bluefunda/cai-cli/issues/18)) ([fd2043d](https://github.com/bluefunda/cai-cli/commit/fd2043ddf6912bd7a26221d0bc613443816db8fc))

## [1.2.2](https://github.com/bluefunda/cai-cli/compare/v1.2.1...v1.2.2) (2026-03-10)


### Bug Fixes

* pass user prompt to GenerateTitle for chat title generation ([#17](https://github.com/bluefunda/cai-cli/issues/17)) ([202a9cd](https://github.com/bluefunda/cai-cli/commit/202a9cd795a02f144afb9166201c0232b2ee097d))
* strip &lt;think&gt; tags from LLM streaming output ([#14](https://github.com/bluefunda/cai-cli/issues/14)) ([fc2a496](https://github.com/bluefunda/cai-cli/commit/fc2a4960aea01abd961a5e44fb34abea735daf0c))

## [1.2.1](https://github.com/bluefunda/cai-cli/compare/v1.2.0...v1.2.1) (2026-02-18)


### Bug Fixes

* homebrew-patch token and standardize release workflow ([#10](https://github.com/bluefunda/cai-cli/issues/10)) ([bc661bf](https://github.com/bluefunda/cai-cli/commit/bc661bfb3e96bccbf00e614541992b2fda0f1265))

## [1.2.0](https://github.com/bluefunda/cai-cli/compare/v1.1.1...v1.2.0) (2026-02-18)


### Features

* **auth:** resolve realm from JWT and add --realm login flag ([#9](https://github.com/bluefunda/cai-cli/issues/9)) ([a38c11c](https://github.com/bluefunda/cai-cli/commit/a38c11c4297cfaeaacfc4224de3c828cff546678))
* graceful session recovery in chat REPL ([06ab454](https://github.com/bluefunda/cai-cli/commit/06ab454dcbfa44df3e2618defb9fb5a5b1c3f290))


### Bug Fixes

* patch homebrew cask with API asset URLs after release ([dfedeed](https://github.com/bluefunda/cai-cli/commit/dfedeede4f01a2d70a1b412b9e02c3e50fa23fc8))

## [1.1.1](https://github.com/bluefunda/cai-cli/compare/v1.1.0...v1.1.1) (2026-02-09)


### Bug Fixes

* auto-generate chat title after first message ([0090e61](https://github.com/bluefunda/cai-cli/commit/0090e61b08c0191425ed67fd51c7672478155a25))

## [1.1.0](https://github.com/bluefunda/cai-cli/compare/v1.0.0...v1.1.0) (2026-02-09)


### Features

* add .deb/.rpm packages and Homebrew cask ([c58ebb2](https://github.com/bluefunda/cai-cli/commit/c58ebb226a51b5b1510fb38e71ec5ff09f531d66))
* add .deb/.rpm packages and Homebrew cask to GoReleaser ([cc0bf8b](https://github.com/bluefunda/cai-cli/commit/cc0bf8b5cd950786693954515e82cb38b5aec1b3))


### Bug Fixes

* combine Release Please and GoReleaser into single workflow ([#4](https://github.com/bluefunda/cai-cli/issues/4)) ([94b2b14](https://github.com/bluefunda/cai-cli/commit/94b2b14746e0a653064dbe14b2bafa353ff519ef))

## 1.0.0 (2026-02-03)


### Features

* add Release Please for automated versioning ([#2](https://github.com/bluefunda/cai-cli/issues/2)) ([e870d98](https://github.com/bluefunda/cai-cli/commit/e870d985f927610dffb20dbf0e35139a520b97cc))
