# Player Spec

CORE-3871 (ADR-0246): plugin-sdk v0.7.0 adds `Bundle.PlayerSpecs`, so a plugin declares how the player presents its Media instead of each client hardcoding it. Declare one `episode` spec: the `audio-long-form` host preset with no overrides, so a podcast plays exactly as the tvOS podcast player did before Player Specs (tvOS 2a3cab67): 15/30 second skips, speed and sleep timer, chapters, Left/Right as skip. Every spec has `schemaVersion` 1 and an explicit `requiredCapabilities`.

Non-goals: change kinds, layouts, scrapers or parsing; set an items label (the items tab takes its title from the child kind's display label). Evidence: package tests (including `RunBundleConformance` and a test pinning the spec IDs with zero validator diagnostics), gofmt, lint and strict specs against plugin-sdk v0.7.0. Rollback: remove the specs; core falls back to the host preset for the media class.
