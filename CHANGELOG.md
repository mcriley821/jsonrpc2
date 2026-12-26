# Changelog

## [1.1.0](https://github.com/mcriley821/jsonrpc2/compare/v1.0.1...v1.1.0) (2026-12-26)


### Features

* add Conn.Shutdown to drain handlers before closing ([#82](https://github.com/mcriley821/jsonrpc2/issues/82)) ([7f5548d](https://github.com/mcriley821/jsonrpc2/commit/7f5548daf6275f12d5c47f38cd5d1244fef8e7d5)), refs [#81](https://github.com/mcriley821/jsonrpc2/issues/81)
* add WithConcurrency option to limit running handlers ([#96](https://github.com/mcriley821/jsonrpc2/issues/96)) ([5fef60c](https://github.com/mcriley821/jsonrpc2/commit/5fef60cc82dca6ee28877f3a438b429785a629e1)), refs [#40](https://github.com/mcriley821/jsonrpc2/issues/40)
* add WithMaxMessageSize stream option ([#71](https://github.com/mcriley821/jsonrpc2/issues/71)) ([ec8ffa8](https://github.com/mcriley821/jsonrpc2/commit/ec8ffa84366ef09525314f521dffdfb8e6fda127)), refs [#54](https://github.com/mcriley821/jsonrpc2/issues/54)
* recover handler panics and reply with InternalError ([#95](https://github.com/mcriley821/jsonrpc2/issues/95)) ([b08422a](https://github.com/mcriley821/jsonrpc2/commit/b08422a45a87c2b7eff1547b44b4a1528f9dc124)), refs [#41](https://github.com/mcriley821/jsonrpc2/issues/41)
* reply InternalError on handler errors; add ShouldCloseError to close ([#69](https://github.com/mcriley821/jsonrpc2/issues/69)) ([a898f3d](https://github.com/mcriley821/jsonrpc2/commit/a898f3d01a4457ff55b8ef0e366873767874d1bc)), refs [#52](https://github.com/mcriley821/jsonrpc2/issues/52)


### Bug Fixes

* log error responses that cannot be correlated to a request ([#74](https://github.com/mcriley821/jsonrpc2/issues/74)) ([ba07dfd](https://github.com/mcriley821/jsonrpc2/commit/ba07dfd40264192d6e32da6640c3333bcb009737)), refs [#57](https://github.com/mcriley821/jsonrpc2/issues/57)
* make Close non-blocking so it can be called from handlers ([9084574](https://github.com/mcriley821/jsonrpc2/commit/908457439c8ce387fadbe8570d1169e0ecc5a693))
* marshal Error.Data in the replier so failures don't close the connection ([#68](https://github.com/mcriley821/jsonrpc2/issues/68)) ([a6ab2a7](https://github.com/mcriley821/jsonrpc2/commit/a6ab2a7ad3106ea8b607ce0d50bff22c88e4611d)), refs [#51](https://github.com/mcriley821/jsonrpc2/issues/51)
* never drop a reply when the replier ctx is done ([#65](https://github.com/mcriley821/jsonrpc2/issues/65)) ([78915a5](https://github.com/mcriley821/jsonrpc2/commit/78915a518374db3cca0a2d6cdf0ce39c75fae532)), refs [#48](https://github.com/mcriley821/jsonrpc2/issues/48)
* only mark a reply as sent after it marshals successfully ([#66](https://github.com/mcriley821/jsonrpc2/issues/66)) ([15f08b8](https://github.com/mcriley821/jsonrpc2/commit/15f08b885e8b8391293ae897b075b15aa0603265)), refs [#49](https://github.com/mcriley821/jsonrpc2/issues/49)
* panic when registering a nil handler on Mux ([#77](https://github.com/mcriley821/jsonrpc2/issues/77)) ([0c9c448](https://github.com/mcriley821/jsonrpc2/commit/0c9c4487cb4a20701c246d4f7e5828b624b48fbd)), refs [#61](https://github.com/mcriley821/jsonrpc2/issues/61)
* preserve numeric request IDs exactly using json.Number ([#72](https://github.com/mcriley821/jsonrpc2/issues/72)) ([2dd3547](https://github.com/mcriley821/jsonrpc2/commit/2dd3547a8d7b6c69a32fd6828b64e39c589a3a35)), refs [#55](https://github.com/mcriley821/jsonrpc2/issues/55)
* reply InternalError when a handler returns without replying ([#70](https://github.com/mcriley821/jsonrpc2/issues/70)) ([b475a05](https://github.com/mcriley821/jsonrpc2/commit/b475a0597b076296181875c4fac29b3a60759a81)), refs [#53](https://github.com/mcriley821/jsonrpc2/issues/53)
* reply with InvalidRequest to malformed messages instead of closing ([#67](https://github.com/mcriley821/jsonrpc2/issues/67)) ([f82d30c](https://github.com/mcriley821/jsonrpc2/commit/f82d30cbb81b0837f14894322fee38017ac8a449)), refs [#50](https://github.com/mcriley821/jsonrpc2/issues/50)
* treat requests with an explicit null id as requests, not notifications ([#73](https://github.com/mcriley821/jsonrpc2/issues/73)) ([a877edb](https://github.com/mcriley821/jsonrpc2/commit/a877edbdf1d4c4144bc7694f0ec1b9de2c501c29)), refs [#56](https://github.com/mcriley821/jsonrpc2/issues/56)
* unblock Call/Notify/Batch on shutdown instead of waiting for done ([9084574](https://github.com/mcriley821/jsonrpc2/commit/908457439c8ce387fadbe8570d1169e0ecc5a693))

## [1.0.1](https://github.com/mcriley821/jsonrpc2/compare/v1.0.0...v1.0.1) (2026-04-29)


### Bug Fixes

* eagerly send responses even in blocking handlers ([#43](https://github.com/mcriley821/jsonrpc2/issues/43)) ([60d568a](https://github.com/mcriley821/jsonrpc2/commit/60d568ac8b5d43f0507fdefea66682c3561338e6))

## 1.0.0 (2026-04-29)


### Features

* add coverage reporting and split lint/test workflows ([1b87844](https://github.com/mcriley821/jsonrpc2/commit/1b87844d8a517621ee6ea7c6c18d19820cf87f1e))
* add PR coverage comment with per-file diff ([3addbfb](https://github.com/mcriley821/jsonrpc2/commit/3addbfb43c689a25955957d1bbe3d45af515cacd))
* Batch calling ([#36](https://github.com/mcriley821/jsonrpc2/issues/36)) ([997307f](https://github.com/mcriley821/jsonrpc2/commit/997307f1769d04abde57a3b1496ad4bd90db5617))
* batch handling only. wip tests ([4021268](https://github.com/mcriley821/jsonrpc2/commit/402126823cdc1d99b8ff03212cec58c984084ac4))
* **conn:** receive-side batch handling (closes [#9](https://github.com/mcriley821/jsonrpc2/issues/9)) ([242e365](https://github.com/mcriley821/jsonrpc2/commit/242e3657137c43086e00882ad67410c7b411d5f3))
* initial commit ([44e8d1c](https://github.com/mcriley821/jsonrpc2/commit/44e8d1c3e6c571763b0eb30c3a10ffea924dacec))


### Bug Fixes

* add omitzero tag to requestObj.ID so notifications omit id field ([c458454](https://github.com/mcriley821/jsonrpc2/commit/c458454077b4e18ad27e6328e87bbfdceee7403c)), closes [#1](https://github.com/mcriley821/jsonrpc2/issues/1)
* add omitzero to requestObj.ID so notifications omit id on wire ([db6810a](https://github.com/mcriley821/jsonrpc2/commit/db6810add0a234fe78c5605e4b684309d54fcadb))
* **conn:** eliminate TOCTOU race between closed check and inflight insert ([456932b](https://github.com/mcriley821/jsonrpc2/commit/456932b77949be50211d8d29bb466021fd4bd1ff))
* **conn:** eliminate TOCTOU race between closed check and inflight insert ([3a3676d](https://github.com/mcriley821/jsonrpc2/commit/3a3676d6445a8c89c395aeb9b83c9410a736717f)), closes [#13](https://github.com/mcriley821/jsonrpc2/issues/13)
* fix lint issues and format ([ff4751a](https://github.com/mcriley821/jsonrpc2/commit/ff4751ab47255e4e95473a131595d5115c5daec0))
* **lint:** exclude gosec G118 for intentional cancel storage pattern ([48d0c57](https://github.com/mcriley821/jsonrpc2/commit/48d0c572caf50117f5d859cd630a777a423f826d))
* **lint:** remove unused nolint:gosec directive ([7745330](https://github.com/mcriley821/jsonrpc2/commit/7745330b52ad9ad8f7c5fdf181c3dc62c001288e))
* **lint:** resolve unparam, nolintlint, and wsl_v5 violations ([333e42e](https://github.com/mcriley821/jsonrpc2/commit/333e42efd2745d4882a6d730ce096799f9cc4616))
* **lint:** restore gosec nolint, allow unused directives in nolintlint ([e0863c7](https://github.com/mcriley821/jsonrpc2/commit/e0863c7972397d927a3e93225d1023086f28eea4))
* **lint:** shorten assert message in TestHandleNotification_RegularRequest_NoReply ([702ae40](https://github.com/mcriley821/jsonrpc2/commit/702ae402b6fac760d41c79e66ae57809f3542913))
* **lint:** use gosec excludes for G118 instead of invalid v2 key ([42cefcd](https://github.com/mcriley821/jsonrpc2/commit/42cefcda32d9cb4266e7902f2b77949eb0586242))
* robust batch detection and correct empty-batch test ([0bda0b4](https://github.com/mcriley821/jsonrpc2/commit/0bda0b4111d2e1c9b725d584dc88a47f87585e0d))
* update Codecov badge URL with correct token and path ([3082a3a](https://github.com/mcriley821/jsonrpc2/commit/3082a3a758a06e870a0ddf67c0f314c89f7a130c))
